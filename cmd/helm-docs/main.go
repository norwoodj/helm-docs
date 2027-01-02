package main

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"sync"

	"github.com/Masterminds/semver/v3"
	log "github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"golang.org/x/mod/module"

	"github.com/norwoodj/helm-docs/pkg/document"
	"github.com/norwoodj/helm-docs/pkg/helm"
)

// parallelProcessIterable runs the visitFn function on each element of the iterable, using
// parallelism number of worker goroutines. The iterable may be a slice or a map. In the case of a
// map, the argument passed to visitFn will be the key.
func parallelProcessIterable(iterable interface{}, parallelism int, visitFn func(elem interface{})) {
	workChan := make(chan interface{})

	wg := &sync.WaitGroup{}
	wg.Add(parallelism)

	for i := 0; i < parallelism; i++ {
		go func() {
			defer wg.Done()
			for elem := range workChan {
				visitFn(elem)
			}
		}()
	}

	iterableValue := reflect.ValueOf(iterable)

	if iterableValue.Kind() == reflect.Map {
		for _, key := range iterableValue.MapKeys() {
			workChan <- key.Interface()
		}
	} else {
		sliceLen := iterableValue.Len()
		for i := 0; i < sliceLen; i++ {
			workChan <- iterableValue.Index(i).Interface()
		}
	}

	close(workChan)
	wg.Wait()
}

func getDocumentationParsingConfigFromArgs() (helm.ChartValuesDocumentationParsingConfig, error) {
	var regexps []*regexp.Regexp
	regexpStrings := viper.GetStringSlice("documentation-strict-ignore-absent-regex")
	for _, item := range regexpStrings {
		regex, err := regexp.Compile(item)
		if err != nil {
			return helm.ChartValuesDocumentationParsingConfig{}, err
		}
		regexps = append(regexps, regex)
	}
	return helm.ChartValuesDocumentationParsingConfig{
		StrictMode:                     viper.GetBool("documentation-strict-mode"),
		AllowedMissingValuePaths:       viper.GetStringSlice("documentation-strict-ignore-absent"),
		AllowedMissingValueRegexps:     regexps,
		SkipChildrenOfDocumentedValues: viper.GetBool("strict-skip-children"),
		AllowSectionOnlyContainers:     viper.GetBool("inherit-sections"),
	}, nil
}

// ParseChartInformation joins --values-file onto each chart directory before
// opening it, so compare the resolved PathError path rather than the raw flag.
func missingDefaultValues(info helm.ChartDocumentationInfo, err error) bool {
	var pathErr *os.PathError
	return errors.Is(err, os.ErrNotExist) && errors.As(err, &pathErr) &&
		pathErr.Path == filepath.Join(info.ChartDirectory, "values.yaml")
}

func readDocumentationInfoByChartPath(chartSearchRoot string, parallelism int) (map[string]helm.ChartDocumentationInfo, error) {
	var fullChartSearchRoot string

	if path.IsAbs(chartSearchRoot) {
		fullChartSearchRoot = chartSearchRoot
	} else {
		cwd, err := os.Getwd()
		if err != nil {
			return nil, fmt.Errorf("error getting working directory: %w", err)
		}

		fullChartSearchRoot = filepath.Join(cwd, chartSearchRoot)
	}

	chartDirs, err := helm.FindChartDirectories(fullChartSearchRoot)
	if err != nil {
		return nil, fmt.Errorf("error finding chart directories: %w", err)
	}

	log.Infof("Found Chart directories [%s]", strings.Join(chartDirs, ", "))

	documentationInfoByChartPath := make(map[string]helm.ChartDocumentationInfo, len(chartDirs))
	documentationInfoByChartPathMu := &sync.Mutex{}

	// Parse all charts for dependency lookup. Strict validation applies after chart selection.
	requireValidTargets := viper.GetBool("check") || viper.IsSet("chart-version")
	selected := viper.GetStringSlice("chart-to-generate")
	// Explicit targets stay missing until discovery finds and parses them.
	checkErrors := make(map[string]error)
	if requireValidTargets {
		for _, chartPath := range selected {
			checkErrors[chartPath] = fmt.Errorf("chart not found: %s", chartPath)
		}
	}
	parallelProcessIterable(chartDirs, parallelism, func(elem interface{}) {
		chartDir := elem.(string)
		chartPath := filepath.Join(chartSearchRoot, chartDir)
		info, err := helm.ParseChartInformation(chartPath, helm.ChartValuesDocumentationParsingConfig{})
		documentationInfoByChartPathMu.Lock()
		defer documentationInfoByChartPathMu.Unlock()
		if err != nil {
			_, requested := checkErrors[chartPath]
			if requireValidTargets && (requested || (len(selected) == 0 && !missingDefaultValues(info, err))) {
				checkErrors[chartPath] = fmt.Errorf("parsing chart %s: %w", chartPath, err)
				return
			}
			log.Warnf("Error parsing information for chart %s, skipping: %s", chartDir, err)
			return
		}
		delete(checkErrors, chartPath)
		documentationInfoByChartPath[info.ChartDirectory] = info
	})

	return documentationInfoByChartPath, errors.Join(slices.Collect(maps.Values(checkErrors))...)
}

func getChartToGenerate(documentationInfoByChartPath map[string]helm.ChartDocumentationInfo) map[string]helm.ChartDocumentationInfo {
	generateDirectories := viper.GetStringSlice("chart-to-generate")
	if len(generateDirectories) == 0 {
		return documentationInfoByChartPath
	}
	documentationInfoToGenerate := make(map[string]helm.ChartDocumentationInfo, len(generateDirectories))
	var skipped = false
	for _, chartDirectory := range generateDirectories {
		if info, ok := documentationInfoByChartPath[chartDirectory]; ok {
			documentationInfoToGenerate[chartDirectory] = info
		} else if !viper.GetBool("check") {
			log.Warnf("Couldn't find documentation Info for <%s> - skipping", chartDirectory)
			skipped = true
		}
	}
	if skipped {
		possibleCharts := []string{}
		for path := range documentationInfoByChartPath {
			possibleCharts = append(possibleCharts, path)
		}
		log.Warnf("Some charts listed in `chart-to-generate` wasn't found. List of charts to choose: [%s]", strings.Join(possibleCharts, ", "))
	}
	return documentationInfoToGenerate
}

type outdatedDocs []string

func (messages outdatedDocs) Error() string {
	return strings.Join(messages, "\n")
}

func writeDocumentation(chartSearchRoot string, documentationInfoByChartPath map[string]helm.ChartDocumentationInfo, dryRun bool, parallelism int, out io.Writer) error {
	templateFiles := viper.GetStringSlice("template-files")
	badgeStyle := viper.GetString("badge-style")
	skipVersionFooter := viper.GetBool("skip-version-footer")

	log.Debugf("Rendering from template files [%s]", strings.Join(templateFiles, ", "))

	documentDependencyValues := viper.GetBool("document-dependency-values")
	documentationInfoToGenerate := getChartToGenerate(documentationInfoByChartPath)
	chartVersion := viper.GetString("chart-version")
	if viper.IsSet("chart-version") {
		if _, err := semver.NewVersion(chartVersion); err != nil {
			return fmt.Errorf("invalid --chart-version %q: %w", chartVersion, err)
		}
		if len(documentationInfoToGenerate) != 1 {
			return fmt.Errorf("--chart-version requires exactly one selected chart, got %d", len(documentationInfoToGenerate))
		}
	}

	config, err := getDocumentationParsingConfigFromArgs()
	if err != nil {
		return fmt.Errorf("error parsing the linting config: %w", err)
	}

	type outdatedFile struct {
		path, chartDir, message string
		diff                    []byte
	}
	var files []outdatedFile
	var failures []error
	var mu sync.Mutex
	parallelProcessIterable(documentationInfoToGenerate, parallelism, func(elem interface{}) {
		info := documentationInfoByChartPath[elem.(string)]
		err := helm.CheckDocumentation(info.ChartValues, info.ChartValuesDescriptions, config)
		if err != nil {
			err = fmt.Errorf("chart %s: %w", info.ChartDirectory, err)
		}
		var dependencyValues []document.DependencyValues
		if err == nil && documentDependencyValues {
			dependencyValues, err = document.GetDependencyValues(info, documentationInfoByChartPath)
			if err != nil {
				err = fmt.Errorf("evaluating dependency values for chart %s: %w", info.ChartDirectory, err)
			}
		}
		if err == nil {
			if chartVersion != "" {
				info.Version = chartVersion
			}
			err = document.GenerateDocumentation(info, chartSearchRoot, templateFiles, dryRun, version, badgeStyle, dependencyValues, skipVersionFooter)
		}
		if err != nil {
			mu.Lock()
			var outdatedErr *document.DocumentationOutdatedError
			if errors.As(err, &outdatedErr) {
				files = append(files, outdatedFile{outdatedErr.Path, info.ChartDirectory, err.Error(), outdatedErr.Diff})
			} else {
				failures = append(failures, err)
			}
			mu.Unlock()
		}
	})
	if len(files) > 0 {
		slices.SortFunc(files, func(a, b outdatedFile) int {
			return cmp.Or(cmp.Compare(a.path, b.path), cmp.Compare(a.chartDir, b.chartDir))
		})
		var chartsByOutput map[string][]string
		outdated := make(outdatedDocs, len(files))
		writeFailed := false
		for i, file := range files {
			outdated[i] = file.message
			if len(file.diff) == 0 {
				continue
			}
			if chartsByOutput == nil {
				chartsByOutput = groupChartsByOutput(documentationInfoToGenerate, viper.GetString("output-file"))
			}
			if charts := chartsByOutput[file.path]; len(charts) > 1 {
				if i == 0 || file.path != files[i-1].path {
					slices.Sort(charts)
					failures = append(failures, fmt.Errorf("conflicting output path %s for charts: %s", file.path, strings.Join(charts, ", ")))
				}
				continue
			}
			if !writeFailed {
				if _, err := out.Write(file.diff); err != nil {
					failures = append(failures, err)
					writeFailed = true
				}
			}
		}
		if len(failures) == 0 {
			return outdated
		}
		failures = append(failures, outdated)
	}
	return errors.Join(failures...)
}

// Include charts whose output already matches, since applying another chart's
// patch to the same path would make their documentation outdated.
func groupChartsByOutput(charts map[string]helm.ChartDocumentationInfo, outputFile string) map[string][]string {
	byOutput := make(map[string][]string)
	for dir := range charts {
		path := filepath.Join(dir, outputFile)
		byOutput[path] = append(byOutput[path], dir)
	}
	return byOutput
}

func helmDocs(cmd *cobra.Command, _ []string) error {
	cmd.SilenceUsage = true
	initializeCli()

	nullDefault := viper.GetString("null-default")
	if nullDefault != "nil" && nullDefault != "null" {
		return fmt.Errorf("invalid --null-default value %q: expected nil or null", nullDefault)
	}

	chartSearchRoot := viper.GetString("chart-search-root")
	dryRun := viper.GetBool("dry-run")
	check := viper.GetBool("check")
	if dryRun && check {
		return errors.New("--check and --dry-run cannot be used together")
	}
	if viper.GetBool("diff") && !check {
		return errors.New("--diff requires --check")
	}
	if viper.IsSet("template-left-delimiter") != viper.IsSet("template-right-delimiter") {
		return errors.New("--template-left-delimiter and --template-right-delimiter must be set together")
	}
	if viper.IsSet("template-left-delimiter") {
		left, right := viper.GetString("template-left-delimiter"), viper.GetString("template-right-delimiter")
		if strings.TrimSpace(left) == "" || strings.TrimSpace(right) == "" || left == right {
			return errors.New("--template-left-delimiter and --template-right-delimiter must be non-blank and distinct")
		}
	}

	parallelism := runtime.NumCPU() * 2

	// On dry runs all output goes to stdout, and so as to not jumble things, generate serially.
	if dryRun {
		parallelism = 1
	}

	documentationInfoByChartPath, err := readDocumentationInfoByChartPath(chartSearchRoot, parallelism)
	if documentationInfoByChartPath == nil || (err != nil && viper.IsSet("chart-version")) {
		return err
	}

	// Check every readable chart even when another selected chart failed to parse.
	generationErr := writeDocumentation(chartSearchRoot, documentationInfoByChartPath, dryRun, parallelism, cmd.OutOrStdout())
	if err != nil {
		return errors.Join(err, generationErr)
	}
	return generationErr
}

// The tag syntax in scripts/release also matches Go pseudo-versions.
var releaseTag = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z]+([.-][0-9A-Za-z]+)*)?$`)

func resolveVersion(injected, moduleVersion string) string {
	if injected != "" {
		if module.IsPseudoVersion(injected) {
			return ""
		}
		if releaseTag.MatchString(injected) {
			return strings.TrimPrefix(injected, "v")
		}
		return injected
	}
	if releaseTag.MatchString(moduleVersion) && !module.IsPseudoVersion(moduleVersion) {
		return strings.TrimPrefix(moduleVersion, "v")
	}
	return ""
}

func resolveVersions(injected, moduleVersion string) (footer, cli string) {
	footer = resolveVersion(injected, moduleVersion)
	if footer != "" {
		return footer, footer
	}
	if injected != "" {
		return "", injected
	}
	if moduleVersion != "" {
		return "", moduleVersion
	}
	return "", "devel"
}

func main() {
	var moduleVersion string
	if info, ok := debug.ReadBuildInfo(); ok {
		moduleVersion = info.Main.Version
	}
	version, cliVersion = resolveVersions(version, moduleVersion)

	command, err := newHelmDocsCommand(helmDocs)
	if err != nil {
		log.Errorf("Failed to create the CLI commander: %s", err)
		os.Exit(1)
	}

	os.Exit(exitCode(command.Execute()))
}

func exitCode(err error) int {
	switch err.(type) {
	case nil:
		return 0
	case outdatedDocs:
		return 2
	default:
		return 1
	}
}
