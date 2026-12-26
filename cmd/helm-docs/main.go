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
		StrictMode:                 viper.GetBool("documentation-strict-mode"),
		AllowedMissingValuePaths:   viper.GetStringSlice("documentation-strict-ignore-absent"),
		AllowedMissingValueRegexps: regexps,
	}, nil
}

func missingDefaultLibraryValues(info helm.ChartDocumentationInfo, err error) bool {
	var pathErr *os.PathError
	return info.Type == "library" && viper.GetString("values-file") == "values.yaml" &&
		errors.Is(err, os.ErrNotExist) && errors.As(err, &pathErr) &&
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
			if requireValidTargets && (requested || (len(selected) == 0 && !missingDefaultLibraryValues(info, err))) {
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
			} else if errors.Is(err, document.ErrDocumentationOutdated) {
				files = append(files, outdatedFile{chartDir: info.ChartDirectory, message: err.Error()})
			} else {
				failures = append(failures, err)
			}
			mu.Unlock()
		}
	})
	if len(files) > 0 {
		slices.SortFunc(files, func(a, b outdatedFile) int {
			return cmp.Or(cmp.Compare(a.path, b.path), cmp.Compare(a.chartDir, b.chartDir), cmp.Compare(a.message, b.message))
		})
		outdated := make(outdatedDocs, len(files))
		printDiff := viper.GetBool("diff")
		for i, file := range files {
			outdated[i] = file.message
			if printDiff && len(file.diff) > 0 {
				if _, err := out.Write(file.diff); err != nil {
					failures = append(failures, err)
					printDiff = false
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

func helmDocs(cmd *cobra.Command, _ []string) error {
	var out io.Writer = os.Stdout
	if cmd != nil {
		cmd.SilenceUsage = true
		out = cmd.OutOrStdout()
	}
	initializeCli()

	chartSearchRoot := viper.GetString("chart-search-root")
	dryRun := viper.GetBool("dry-run")
	if dryRun && viper.GetBool("check") {
		return errors.New("--check and --dry-run cannot be used together")
	}
	if viper.GetBool("diff") && !viper.GetBool("check") {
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
	generationErr := writeDocumentation(chartSearchRoot, documentationInfoByChartPath, dryRun, parallelism, out)
	if err != nil {
		return errors.Join(err, generationErr)
	}
	return generationErr
}

// Match the tags produced by scripts/release so pseudo-versions never become release links.
var releaseTag = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)

func resolveVersion(injected, moduleVersion string) string {
	if injected != "" {
		return injected
	}
	if releaseTag.MatchString(moduleVersion) {
		return strings.TrimPrefix(moduleVersion, "v")
	}
	return ""
}

func main() {
	if info, ok := debug.ReadBuildInfo(); ok {
		version = resolveVersion(version, info.Main.Version)
	}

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
