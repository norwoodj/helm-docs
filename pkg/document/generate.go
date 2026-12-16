package document

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/norwoodj/helm-docs/pkg/helm"
	log "github.com/sirupsen/logrus"
	"github.com/spf13/viper"
)

func getOutputFile(chartDirectory string, dryRun bool) (*os.File, error) {
	if dryRun {
		return os.Stdout, nil
	}

	outputFile := viper.GetString("output-file")
	f, err := os.Create(filepath.Join(chartDirectory, outputFile))

	if err != nil {
		return nil, err
	}

	return f, err
}

func PrintDocumentation(chartDocumentationInfo helm.ChartDocumentationInfo, chartSearchRoot string, templateFiles []string, dryRun bool, helmDocsVersion string, badgeStyle string, dependencyValues []DependencyValues, skipVersionFooter bool) {
	log.Infof("Generating README Documentation for chart %s", chartDocumentationInfo.ChartDirectory)

	chartDocumentationTemplate, err := newChartDocumentationTemplate(
		chartDocumentationInfo,
		chartSearchRoot,
		templateFiles,
		badgeStyle,
	)

	if err != nil {
		log.Warnf("Error generating gotemplates for chart %s: %s", chartDocumentationInfo.ChartDirectory, err)
		return
	}

	chartTemplateDataObject, err := getChartTemplateData(chartDocumentationInfo, helmDocsVersion, dependencyValues, skipVersionFooter)
	if err != nil {
		log.Warnf("Error generating template data for chart %s: %s", chartDocumentationInfo.ChartDirectory, err)
		return
	}

	outputFile, err := getOutputFile(chartDocumentationInfo.ChartDirectory, dryRun)
	if err != nil {
		log.Warnf("Could not open chart README file %s, skipping chart", filepath.Join(chartDocumentationInfo.ChartDirectory, viper.GetString("output-file")))
		return
	}

	if !dryRun {
		defer func() {
			if err := outputFile.Close(); err != nil {
				log.Warnf("Error closing documentation file %s: %s", outputFile.Name(), err)
			}
		}()
	}

	var output bytes.Buffer
	err = chartDocumentationTemplate.Execute(&output, chartTemplateDataObject)
	if err != nil {
		log.Warnf("Error generating documentation for chart %s: %s", chartDocumentationInfo.ChartDirectory, err)
	}

	output = applyMarkDownFormat(output)
	_, err = output.WriteTo(outputFile)
	if err != nil {
		log.Warnf("Error generating documentation file for chart %s: %s", chartDocumentationInfo.ChartDirectory, err)
	}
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
