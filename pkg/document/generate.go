package document

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/norwoodj/helm-docs/pkg/helm"
	log "github.com/sirupsen/logrus"
	"github.com/spf13/viper"
)

// PrintDocumentation calls GenerateDocumentation and logs any error as a warning.
func PrintDocumentation(chartDocumentationInfo helm.ChartDocumentationInfo, chartSearchRoot string, templateFiles []string, dryRun bool, helmDocsVersion string, badgeStyle string, dependencyValues []DependencyValues, skipVersionFooter bool) {
	if err := GenerateDocumentation(chartDocumentationInfo, chartSearchRoot, templateFiles, dryRun, helmDocsVersion, badgeStyle, dependencyValues, skipVersionFooter); err != nil {
		log.Warn(err)
	}
}

// ErrDocumentationOutdated indicates a missing or outdated output file in check mode.
var ErrDocumentationOutdated = errors.New("missing or outdated documentation")

// DocumentationOutdatedError describes a missing or outdated output file in check mode,
// optionally carrying a unified diff when diff output is requested.
type DocumentationOutdatedError struct {
	Path string
	Diff []byte
}

func (e *DocumentationOutdatedError) Error() string {
	return fmt.Sprintf("%s: %s", ErrDocumentationOutdated, e.Path)
}

func (e *DocumentationOutdatedError) Unwrap() error {
	return ErrDocumentationOutdated
}

// GenerateDocumentation renders a chart before writing to its output file or,
// for a dry run, stdout. It returns rendering and output errors with the chart path.
// In check mode it compares the rendered bytes with the output file without
// writing and returns a *DocumentationOutdatedError on a mismatch.
func GenerateDocumentation(chartDocumentationInfo helm.ChartDocumentationInfo, chartSearchRoot string, templateFiles []string, dryRun bool, helmDocsVersion string, badgeStyle string, dependencyValues []DependencyValues, skipVersionFooter bool) error {
	chartDir := chartDocumentationInfo.ChartDirectory
	log.Infof("Generating README Documentation for chart %s", chartDir)

	chartDocumentationTemplate, err := newChartDocumentationTemplate(
		chartDocumentationInfo,
		chartSearchRoot,
		templateFiles,
		badgeStyle,
	)
	if err != nil {
		return fmt.Errorf("preparing template for chart %s: %w", chartDir, err)
	}

	chartTemplateDataObject, err := getChartTemplateData(chartDocumentationInfo, helmDocsVersion, dependencyValues, skipVersionFooter)
	if err != nil {
		return fmt.Errorf("generating template data for chart %s: %w", chartDir, err)
	}

	var output bytes.Buffer
	if err := chartDocumentationTemplate.Execute(&output, chartTemplateDataObject); err != nil {
		return fmt.Errorf("executing template for chart %s: %w", chartDir, err)
	}

	output = applyMarkDownFormat(output)
	if dryRun {
		_, err = output.WriteTo(os.Stdout)
	} else {
		outputPath := filepath.Join(chartDir, viper.GetString("output-file"))
		if viper.GetBool("check") {
			var displayPath string
			if viper.GetBool("diff") {
				displayPath, err = formatDiffPath(chartSearchRoot, outputPath)
				if err != nil {
					return err
				}
			}
			existing, readErr := os.ReadFile(outputPath)
			missing := errors.Is(readErr, os.ErrNotExist)
			if readErr != nil && !missing {
				return readErr
			}
			if !missing && bytes.Equal(existing, output.Bytes()) {
				return nil
			}
			var diff []byte
			if displayPath != "" {
				diff = unifiedDiff(displayPath, existing, missing, output.Bytes())
			}
			return &DocumentationOutdatedError{Path: outputPath, Diff: diff}
		}
		file, createErr := os.Create(outputPath)
		if createErr != nil {
			return fmt.Errorf("creating documentation for chart %s: %w", chartDir, createErr)
		}
		_, writeErr := output.WriteTo(file)
		err = errors.Join(writeErr, file.Close())
	}
	if err != nil {
		return fmt.Errorf("writing documentation for chart %s: %w", chartDir, err)
	}
	return nil
}

func applyMarkDownFormat(output bytes.Buffer) bytes.Buffer {
	outputString := output.String()
	// A single trailing space after text is template noise. Two or more trailing
	// spaces after text are a Markdown hard line break and stay intact.
	re := regexp.MustCompile(`([^ \r\n]) \n`)
	outputString = re.ReplaceAllString(outputString, "$1\n")
	// A line of only spaces loses one. nindent emits that padding on an empty value.
	re = regexp.MustCompile(`(?m)^ ( *)\n`)
	outputString = re.ReplaceAllString(outputString, "$1\n")

	re = regexp.MustCompile(`\n{3,}`)
	outputString = re.ReplaceAllString(outputString, "\n\n")
	content := strings.TrimRight(outputString, "\r\n")
	output.Reset()
	if content == "" {
		return output
	}

	output.WriteString(content)
	if strings.HasPrefix(outputString[len(content):], "\r\n") {
		output.WriteByte('\r')
	}
	output.WriteByte('\n')

	return output
}
