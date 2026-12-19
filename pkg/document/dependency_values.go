package document

import (
	"bytes"
	"cmp"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Masterminds/semver/v3"
	log "github.com/sirupsen/logrus"
	"go.yaml.in/yaml/v3"
	"helm.sh/helm/v4/pkg/chart/loader/archive"

	"github.com/norwoodj/helm-docs/pkg/helm"
)

type DependencyValues struct {
	Prefix                  string
	ChartValues             *yaml.Node
	ChartValuesDescriptions map[string]helm.ChartValueDescription
}

type dependencyChart struct {
	helm.ChartDocumentationInfo
	files  map[string][]byte
	budget *archive.BudgetedReader
}

// GetDependencyValues collects declared dependency values from discovered chart
// directories and locally vendored packages. Unresolved dependencies log a warning.
func GetDependencyValues(root helm.ChartDocumentationInfo, allChartInfoByChartPath map[string]helm.ChartDocumentationInfo) ([]DependencyValues, error) {
	chart := dependencyChart{ChartDocumentationInfo: root}
	return chart.values(allChartInfoByChartPath, "", 0), nil
}

func (root dependencyChart) values(charts map[string]helm.ChartDocumentationInfo, prefix string, depth int) []DependencyValues {
	var result []DependencyValues
	for _, dep := range root.Dependencies {
		child, err := root.resolve(dep, charts, depth)
		if err != nil {
			log.Warnf("Skipping values for dependency %q in %q: %v", prefix+dep.Name, root.ChartDirectory, err)
			continue
		}

		depPrefix := prefix + cmp.Or(dep.Alias, dep.Name)
		result = append(result, DependencyValues{
			Prefix:                  depPrefix,
			ChartValues:             child.ChartValues,
			ChartValuesDescriptions: child.ChartValuesDescriptions,
		})
		result = append(result, child.values(charts, depPrefix+".", depth+1)...)
	}
	return result
}

func (root dependencyChart) resolve(dep helm.ChartRequirementsItem, charts map[string]helm.ChartDocumentationInfo, depth int) (dependencyChart, error) {
	if depth >= archive.MaxChartDependencyDepth {
		return dependencyChart{}, fmt.Errorf("maximum chart dependency depth exceeded")
	}

	chartsDir := filepath.Join(root.ChartDirectory, "charts")
	dir := filepath.Join(chartsDir, dep.Name)
	local := dep.Repository == "" || strings.HasPrefix(dep.Repository, "file://")
	// A package can contain both the file:// source and its vendored copy.
	// Resolve source paths only for charts on disk.
	if local && root.files == nil {
		if dep.Repository != "" {
			dir = filepath.Join(root.ChartDirectory, strings.TrimPrefix(dep.Repository, "file://"))
		}
		info, ok := charts[dir]
		if !ok {
			return dependencyChart{}, fmt.Errorf("dependency with path %q was not found", dir)
		}
		return dependencyChart{ChartDocumentationInfo: info}, nil
	}
	if !local {
		repo := strings.ToLower(dep.Repository)
		if !strings.HasPrefix(repo, "oci://") && !strings.HasPrefix(repo, "https://") && !strings.HasPrefix(repo, "http://") {
			return dependencyChart{}, fmt.Errorf("unsupported remote dependency repository")
		}
	}

	if !filepath.IsLocal(dep.Name) || filepath.Base(dep.Name) != dep.Name || dep.Name == "." {
		return dependencyChart{}, fmt.Errorf("invalid dependency name")
	}
	dep.Version = cmp.Or(dep.Version, "*")
	constraint, err := semver.NewConstraint(dep.Version)
	if err != nil {
		return dependencyChart{}, fmt.Errorf("invalid version constraint %q: %w", dep.Version, err)
	}

	paths, err := root.archivePaths(chartsDir, dep.Name, constraint)
	if err != nil {
		return dependencyChart{}, err
	}
	_, found := charts[dir]
	if root.files != nil {
		_, found = root.files[filepath.Join(dir, "Chart.yaml")]
	}
	if found {
		paths = append(paths, dir)
	}

	var match dependencyChart
	var matchedPath string
	for _, path := range paths {
		child, err := root.load(path, path == dir, charts)
		if err != nil {
			log.Warnf("Skipping vendored chart %q: %v", path, err)
			continue
		}
		version, err := semver.NewVersion(child.Version)
		if child.Name != dep.Name || err != nil || !constraint.Check(version) {
			log.Warnf("Skipping %q: Chart.yaml declares %q version %q, expected %q version %q", path, child.Name, child.Version, dep.Name, dep.Version)
			continue
		}
		if path != dir && filepath.Base(path) != dep.Name+"-"+child.Version+".tgz" {
			log.Warnf("Skipping %q: archive name disagrees with Chart.yaml version %q", path, child.Version)
			continue
		}
		if child.ChartValues == nil || (len(child.ChartValues.Content) > 0 && child.ChartValues.Content[0].Kind != yaml.MappingNode) {
			log.Warnf("Skipping %q: values file must resolve to a map", path)
			continue
		}
		if matchedPath != "" {
			return dependencyChart{}, fmt.Errorf("ambiguous matches for version %q: %q and %q", dep.Version, matchedPath, path)
		}
		match, matchedPath = child, path
	}
	if matchedPath == "" {
		return dependencyChart{}, fmt.Errorf("no matching vendored chart for version %q in %q", dep.Version, chartsDir)
	}
	return match, nil
}

func (root dependencyChart) archivePaths(dir, name string, constraint *semver.Constraints) ([]string, error) {
	var paths []string
	add := func(filename string) {
		version, ok := strings.CutPrefix(filename, name+"-")
		if !ok || !strings.HasSuffix(version, ".tgz") {
			return
		}
		v, err := semver.NewVersion(strings.TrimSuffix(version, ".tgz"))
		if err == nil && constraint.Check(v) {
			paths = append(paths, filepath.Join(dir, filename))
		}
	}

	if root.files != nil {
		for path := range root.files {
			if filepath.Dir(path) == dir {
				add(filepath.Base(path))
			}
		}
		slices.Sort(paths)
		return paths, nil
	}
	info, err := os.Lstat(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%q is not a chart directory", dir)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if entry.Type().IsRegular() {
			add(entry.Name())
		}
	}
	return paths, nil
}

func (root dependencyChart) load(path string, directory bool, charts map[string]helm.ChartDocumentationInfo) (dependencyChart, error) {
	if directory {
		if root.files == nil {
			return dependencyChart{ChartDocumentationInfo: charts[path]}, nil
		}
		info, err := helm.ParseArchivedChart(path, root.files)
		return dependencyChart{info, root.files, root.budget}, err
	}

	var reader io.Reader
	if root.files != nil {
		reader = bytes.NewReader(root.files[path])
	} else {
		file, err := os.Open(path)
		if err != nil {
			return dependencyChart{}, err
		}
		defer func() {
			if err := file.Close(); err != nil {
				log.Warnf("Error closing chart archive %s: %s", path, err)
			}
		}()
		reader = file
		root.budget = archive.NewBudgetedReader(archive.MaxDecompressedChartSize, archive.MaxChartTarEntryCount)
	}
	entries, err := archive.LoadArchiveFilesWithBudget(reader, root.budget)
	if err != nil {
		return dependencyChart{}, err
	}
	files := make(map[string][]byte, len(entries))
	for _, entry := range entries {
		name := filepath.Join(path, filepath.FromSlash(entry.Name))
		if _, exists := files[name]; exists {
			return dependencyChart{}, fmt.Errorf("duplicate archive entry %q", entry.Name)
		}
		files[name] = entry.Data
	}
	info, err := helm.ParseArchivedChart(path, files)
	return dependencyChart{info, files, root.budget}, err
}
