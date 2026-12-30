package document

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/template"
	"text/template/parse"

	"github.com/norwoodj/helm-docs/pkg/util"

	log "github.com/sirupsen/logrus"
	"github.com/spf13/viper"

	"github.com/norwoodj/helm-docs/pkg/helm"
)

const defaultDocumentationTemplate = `{{ template "chart.header" . }}
{{ template "chart.deprecationWarning" . }}

{{ template "chart.badgesSection" . }}

{{ template "chart.description" . }}

{{ template "chart.homepageLine" . }}

{{ template "chart.maintainersSection" . }}

{{ template "chart.sourcesSection" . }}

{{ template "chart.requirementsSection" . }}

{{ template "chart.valuesSectionMd" . }}

{{ template "chart.extras" . }}

{{- if not .SkipVersionFooter }}
{{ template "helm-docs.versionFooter" . }}
{{- end }}
`

func getNameTemplate() string {
	nameBuilder := strings.Builder{}
	nameBuilder.WriteString(`{{ define "chart.name" }}`)
	nameBuilder.WriteString("{{ .Name }}")
	nameBuilder.WriteString("{{ end }}")

	return nameBuilder.String()
}

func getHeaderTemplate() string {
	headerTemplateBuilder := strings.Builder{}
	headerTemplateBuilder.WriteString(`{{ define "chart.header" }}`)
	headerTemplateBuilder.WriteString("# {{ .Name }}\n")
	headerTemplateBuilder.WriteString("{{ end }}")

	return headerTemplateBuilder.String()
}

func getDeprecatedTemplate() string {
	deprecatedTemplateBuilder := strings.Builder{}
	deprecatedTemplateBuilder.WriteString(`{{ define "chart.deprecationWarning" }}`)
	deprecatedTemplateBuilder.WriteString("{{ if .Deprecated }}> **:exclamation: This Helm Chart is deprecated!**{{ end }}")
	deprecatedTemplateBuilder.WriteString("{{ end }}")

	return deprecatedTemplateBuilder.String()
}

func getVersionTemplates(badgeStyle string) string {
	versionBuilder := strings.Builder{}
	versionBuilder.WriteString(`{{ define "chart.version" }}{{ .Version }}{{ end }}`)
	versionBuilder.WriteString(`{{ define "chart.versionBadge" }}`)
	fmt.Fprintf(&versionBuilder, `![Version: {{ .Version }}](https://img.shields.io/badge/Version-{{ .Version | replace "-" "--" }}-informational?style=%s) `, badgeStyle)
	versionBuilder.WriteString("{{ end }}")

	return versionBuilder.String()
}

func getTypeTemplate(badgeStyle string) string {
	typeBuilder := strings.Builder{}
	typeBuilder.WriteString(`{{ define "chart.type" }}{{ .Type }}{{ end }}`)
	typeBuilder.WriteString(`{{ define "chart.typeBadge" }}`)
	fmt.Fprintf(&typeBuilder, "{{ if .Type }}![Type: {{ .Type }}](https://img.shields.io/badge/Type-{{ .Type }}-informational?style=%s) {{ end }}", badgeStyle)
	typeBuilder.WriteString("{{ end }}")

	return typeBuilder.String()
}

func getAppVersionTemplate(badgeStyle string) string {
	appVersionBuilder := strings.Builder{}
	appVersionBuilder.WriteString(`{{ define "chart.appVersion" }}{{ .AppVersion }}{{ end }}`)
	appVersionBuilder.WriteString(`{{ define "chart.appVersionBadge" }}`)
	fmt.Fprintf(&appVersionBuilder, `{{ if .AppVersion }}![AppVersion: {{ .AppVersion }}](https://img.shields.io/badge/AppVersion-{{ .AppVersion | replace "-" "--" }}-informational?style=%s) {{ end }}`, badgeStyle)
	appVersionBuilder.WriteString("{{ end }}")

	return appVersionBuilder.String()
}

func getBadgesTemplates() string {
	badgeBuilder := strings.Builder{}
	badgeBuilder.WriteString(`{{ define "chart.badgesSection" }}`)
	badgeBuilder.WriteString(`{{ template "chart.versionBadge" . }}{{ template "chart.typeBadge" . }}{{ template "chart.appVersionBadge" . }}`)
	badgeBuilder.WriteString("{{ end }}")

	return badgeBuilder.String()
}

func getDescriptionTemplate() string {
	descriptionBuilder := strings.Builder{}
	descriptionBuilder.WriteString(`{{ define "chart.description" }}`)
	descriptionBuilder.WriteString("{{ if .Description }}{{ .Description }}{{ end }}")
	descriptionBuilder.WriteString("{{ end }}")

	return descriptionBuilder.String()
}

func getHomepageTemplate() string {
	homepageBuilder := strings.Builder{}
	homepageBuilder.WriteString(`{{ define "chart.homepage" }}{{ .Home }}{{ end }}`)
	homepageBuilder.WriteString(`{{ define "chart.homepageLine" }}`)
	homepageBuilder.WriteString("{{ if .Home }}**Homepage:** <{{ .Home }}>{{ end }}")
	homepageBuilder.WriteString("{{ end }}")

	return homepageBuilder.String()
}

func getMaintainersTemplate() string {
	maintainerBuilder := strings.Builder{}
	maintainerBuilder.WriteString(`{{ define "chart.maintainersHeader" }}## Maintainers{{ end }}`)

	maintainerBuilder.WriteString(`{{ define "chart.maintainersTable" }}`)
	maintainerBuilder.WriteString("| Name | Email | URL |\n")
	maintainerBuilder.WriteString("| ---- | ------ | --- |\n")
	maintainerBuilder.WriteString("  {{- range .Maintainers }}")
	maintainerBuilder.WriteString("\n| {{ .Name }} | {{ if .Email }}<{{ .Email }}>{{ end }} | {{ if .Url }}<{{ .Url }}>{{ end }} |")
	maintainerBuilder.WriteString("  {{- end }}")
	maintainerBuilder.WriteString("{{ end }}")

	maintainerBuilder.WriteString(`{{ define "chart.maintainersSection" }}`)
	maintainerBuilder.WriteString("{{ if .Maintainers }}")
	maintainerBuilder.WriteString(`{{ template "chart.maintainersHeader" . }}`)
	maintainerBuilder.WriteString("\n\n")
	maintainerBuilder.WriteString(`{{ template "chart.maintainersTable" . }}`)
	maintainerBuilder.WriteString("{{ end }}")
	maintainerBuilder.WriteString("{{ end }}")

	return maintainerBuilder.String()
}

func getSourceLinkTemplates() string {
	sourceLinkBuilder := strings.Builder{}
	sourceLinkBuilder.WriteString(`{{ define "chart.sourcesHeader" }}## Source Code{{ end}}`)

	sourceLinkBuilder.WriteString(`{{ define "chart.sourcesList" }}`)
	sourceLinkBuilder.WriteString("{{- range .Sources }}")
	sourceLinkBuilder.WriteString("\n* <{{ . }}>")
	sourceLinkBuilder.WriteString("{{- end }}")
	sourceLinkBuilder.WriteString("{{ end }}")

	sourceLinkBuilder.WriteString(`{{ define "chart.sourcesSection" }}`)
	sourceLinkBuilder.WriteString("{{ if .Sources }}")
	sourceLinkBuilder.WriteString(`{{ template "chart.sourcesHeader" . }}`)
	sourceLinkBuilder.WriteString("\n")
	sourceLinkBuilder.WriteString(`{{ template "chart.sourcesList" . }}`)
	sourceLinkBuilder.WriteString("{{ end }}")
	sourceLinkBuilder.WriteString("{{ end }}")

	return sourceLinkBuilder.String()
}

func getRequirementsTableTemplates() string {
	requirementsSectionBuilder := strings.Builder{}
	requirementsSectionBuilder.WriteString(`{{ define "chart.requirementsHeader" }}## Requirements{{ end }}`)

	requirementsSectionBuilder.WriteString(`{{ define "chart.kubeVersion" }}{{ .KubeVersion }}{{ end }}`)
	requirementsSectionBuilder.WriteString(`{{ define "chart.kubeVersionLine" }}`)
	requirementsSectionBuilder.WriteString("{{ if .KubeVersion }}Kubernetes: `{{ .KubeVersion }}`{{ end }}")
	requirementsSectionBuilder.WriteString("{{ end }}")

	requirementsSectionBuilder.WriteString(`{{ define "chart.requirementsTable" }}`)
	requirementsSectionBuilder.WriteString("| Repository | Name | Version |{{ if .HasConditionColumn }} Condition |{{ end }}\n")
	requirementsSectionBuilder.WriteString("|------------|------|---------|{{ if .HasConditionColumn }}-----------|{{ end }}")
	requirementsSectionBuilder.WriteString("  {{- range .Dependencies }}")
	requirementsSectionBuilder.WriteString("\n| {{ .Repository }} | {{ if .Alias }}{{ .Alias }}({{ .Name }}){{ else }}{{ .Name }}{{ end }} | {{ .Version }} |")
	requirementsSectionBuilder.WriteString("{{ if $.HasConditionColumn }} {{ .Condition }} |{{ end }}")
	requirementsSectionBuilder.WriteString("  {{- end }}")
	requirementsSectionBuilder.WriteString("{{ end }}")

	requirementsSectionBuilder.WriteString(`{{ define "chart.requirementsSection" }}`)
	requirementsSectionBuilder.WriteString("{{ if or .Dependencies .KubeVersion }}")
	requirementsSectionBuilder.WriteString(`{{ template "chart.requirementsHeader" . }}`)
	requirementsSectionBuilder.WriteString("\n\n")
	requirementsSectionBuilder.WriteString("{{ if .KubeVersion }}")
	requirementsSectionBuilder.WriteString(`{{ template "chart.kubeVersionLine" . }}`)
	requirementsSectionBuilder.WriteString("\n\n")
	requirementsSectionBuilder.WriteString("{{ end }}")
	requirementsSectionBuilder.WriteString("{{ if .Dependencies }}")
	requirementsSectionBuilder.WriteString(`{{ template "chart.requirementsTable" . }}`)
	requirementsSectionBuilder.WriteString("{{ end }}")
	requirementsSectionBuilder.WriteString("{{ end }}")
	requirementsSectionBuilder.WriteString("{{ end }}")

	return requirementsSectionBuilder.String()
}

func getValuesTableTemplates() string {
	valuesSectionBuilder := strings.Builder{}
	valuesSectionBuilder.WriteString(`{{ define "chart.valuesHeader" }}## Values{{ end }}`)

	valuesSectionBuilder.WriteString(`{{ define "chart.valueKeyColumnRenderMd" }}`)
	valuesSectionBuilder.WriteString("{{ .Key }}")
	valuesSectionBuilder.WriteString("{{ end }}")

	valuesSectionBuilder.WriteString(`{{ define "chart.valueTypeColumnRenderMd" }}`)
	valuesSectionBuilder.WriteString("{{ .Type }}")
	valuesSectionBuilder.WriteString("{{ end }}")

	valuesSectionBuilder.WriteString(`{{ define "chart.valueDefaultColumnRenderMd" }}`)
	valuesSectionBuilder.WriteString("{{ if .Default }}{{ .Default }}{{ else }}{{ .AutoDefault }}{{ end }}")
	valuesSectionBuilder.WriteString("{{ end }}")

	valuesSectionBuilder.WriteString(`{{ define "chart.valueDescriptionColumnRenderMd" }}`)
	valuesSectionBuilder.WriteString("{{ if .Description }}{{ .Description }}{{ else }}{{ .AutoDescription }}{{ end }}")
	valuesSectionBuilder.WriteString("{{ end }}")

	valuesSectionBuilder.WriteString(`{{ define "chart.valueExampleColumnRenderMd" }}{{ .MarkdownExample }}{{ end }}`)

	const header = `| Key | Type | Default | Description |{{ if $hasExampleColumn }} Example |{{ end }}
|-----|------|---------|-------------|{{ if $hasExampleColumn }}---------|{{ end }}
`
	// Escape here because HTML shares several column templates.
	const row = `| {{ include "chart.valueKeyColumnRenderMd" . | escapeMarkdownTableCell }}` +
		` | {{ include "chart.valueTypeColumnRenderMd" . | escapeMarkdownTableCell }}` +
		` | {{ include "chart.valueDefaultColumnRenderMd" . | escapeMarkdownTableCell }}` +
		` | {{ include "chart.valueDescriptionColumnRenderMd" . | escapeMarkdownTableCell }} |` +
		`{{ if $hasExampleColumn }} {{ template "chart.valueExampleColumnRenderMd" . }} |{{ end }}`
	valuesSectionBuilder.WriteString(`{{ define "chart.valuesTable" }}`)
	valuesSectionBuilder.WriteString("{{ if .Sections.Sections }}")
	valuesSectionBuilder.WriteString("{{ range .Sections.Sections }}")
	valuesSectionBuilder.WriteString("{{ $hasExampleColumn := .HasExampleColumn }}")
	valuesSectionBuilder.WriteString("\n")
	valuesSectionBuilder.WriteString("\n### {{ .SectionName }}\n")
	valuesSectionBuilder.WriteString("\n")
	valuesSectionBuilder.WriteString(header)
	valuesSectionBuilder.WriteString("  {{- range .SectionItems }}")
	valuesSectionBuilder.WriteString("\n" + row)
	valuesSectionBuilder.WriteString("  {{- end }}")
	valuesSectionBuilder.WriteString("{{- end }}")
	valuesSectionBuilder.WriteString("{{ if .Sections.DefaultSection.SectionItems}}")
	valuesSectionBuilder.WriteString("{{ $hasExampleColumn := .Sections.DefaultSection.HasExampleColumn }}")
	valuesSectionBuilder.WriteString("\n")
	valuesSectionBuilder.WriteString("\n### {{ .Sections.DefaultSection.SectionName }}\n")
	valuesSectionBuilder.WriteString("\n")
	valuesSectionBuilder.WriteString(header)
	valuesSectionBuilder.WriteString("  {{- range .Sections.DefaultSection.SectionItems }}")
	valuesSectionBuilder.WriteString("\n" + row)
	valuesSectionBuilder.WriteString("  {{- end }}")
	valuesSectionBuilder.WriteString("{{ end }}")
	valuesSectionBuilder.WriteString("{{ else }}")
	valuesSectionBuilder.WriteString("{{ $hasExampleColumn := .HasExampleColumn }}")
	valuesSectionBuilder.WriteString(header)
	valuesSectionBuilder.WriteString("  {{- range .Values }}")
	valuesSectionBuilder.WriteString("\n" + row)
	valuesSectionBuilder.WriteString("  {{- end }}")
	valuesSectionBuilder.WriteString("{{ end }}")
	valuesSectionBuilder.WriteString("{{ end }}")

	// TODO: Remove this block and rename `chart.valuesTable` to `chart.valuesTableMd` in the future
	valuesSectionBuilder.WriteString(`{{ define "chart.valuesTableMd" }}`)
	valuesSectionBuilder.WriteString(`{{ template "chart.valuesTable" . }}`)
	valuesSectionBuilder.WriteString("{{ end }}")

	valuesSectionBuilder.WriteString(`{{ define "chart.valuesSection" }}`)
	valuesSectionBuilder.WriteString("{{ if .Values }}")
	valuesSectionBuilder.WriteString(`{{ template "chart.valuesHeader" . }}`)
	valuesSectionBuilder.WriteString("\n\n")
	valuesSectionBuilder.WriteString(`{{ template "chart.valuesTableMd" . }}`)
	valuesSectionBuilder.WriteString("{{ end }}")
	valuesSectionBuilder.WriteString("{{ end }}")

	// TODO: Remove this block and rename `chart.valuesTable` to `chart.valuesTableMd` in the future
	valuesSectionBuilder.WriteString(`{{ define "chart.valuesSectionMd" }}`)
	valuesSectionBuilder.WriteString(`{{ template "chart.valuesSection" . }}`)
	valuesSectionBuilder.WriteString("{{ end }}")

	// For HTML tables
	valuesSectionBuilder.WriteString(`{{ define "chart.valueKeyColumnRenderHtml" }}`)
	valuesSectionBuilder.WriteString(`{{ template "chart.valueKeyColumnRenderMd" . }}`)
	valuesSectionBuilder.WriteString("{{ end }}")

	valuesSectionBuilder.WriteString(`{{ define "chart.valueTypeColumnRenderHtml" }}`)
	valuesSectionBuilder.WriteString(`{{ template "chart.valueTypeColumnRenderMd" . }}`)
	valuesSectionBuilder.WriteString("{{ end }}")

	valuesSectionBuilder.WriteString(`{{ define "chart.valueDescriptionColumnRenderHtml" }}`)
	valuesSectionBuilder.WriteString(`{{ template "chart.valueDescriptionColumnRenderMd" . }}`)
	valuesSectionBuilder.WriteString("{{ end }}")

	valuesSectionBuilder.WriteString(`
{{ define "chart.valueDefaultColumnRender" }}
{{- $defaultValue := (default .Default .AutoDefault)  -}}
{{- if $defaultValue -}}
{{- $notationType := .NotationType }}
{{- if (and (hasPrefix "` + "`" + `" $defaultValue) (hasSuffix "` + "`" + `" $defaultValue) ) -}}
{{- $defaultValue = (toPrettyJson (fromJson (trimAll "` + "`" + `" (default .Default .AutoDefault) ) ) ) -}}
{{- $notationType = "json" }}
{{- end -}}
<pre lang="{{ $notationType }}">
{{- if (eq $notationType "tpl" ) }}
{{ .Key }}: |
{{- $defaultValue | nindent 2 }}
{{- else }}
{{ $defaultValue }}
{{- end }}
</pre>
{{ end -}}
{{ end }}

{{ define "chart.valueExampleColumnRenderHtml" }}{{ with .Example }}<pre>{{ html . }}</pre>{{ end }}{{ end }}

{{ define "chart.valuesTableHtml" }}
{{ if .Sections.Sections }}
{{- range .Sections.Sections }}{{ $hasExampleColumn := .HasExampleColumn }}
<h3>{{- .SectionName }}</h3>
<table>
	<thead>
		<th>Key</th>
		<th>Type</th>
		<th>Default</th>
		<th>Description</th>
		{{- if $hasExampleColumn }}
		<th>Example</th>
		{{- end }}
	</thead>
	<tbody>
	{{- range .SectionItems }}
		<tr>
			<td>{{ template "chart.valueKeyColumnRenderHtml" . }}</td>
			<td>{{ template "chart.valueTypeColumnRenderHtml" . }}</td>
			<td>{{ template "chart.valueDefaultColumnRenderHtml" . }}</td>
			<td>{{ template "chart.valueDescriptionColumnRenderHtml" . }}</td>
			{{- if $hasExampleColumn }}
			<td>{{ template "chart.valueExampleColumnRenderHtml" . }}</td>
			{{- end }}
		</tr>
	{{- end }}
	</tbody>
</table>
{{- end }}
{{ if .Sections.DefaultSection.SectionItems }}{{ $hasExampleColumn := .Sections.DefaultSection.HasExampleColumn }}
<h3>{{- .Sections.DefaultSection.SectionName }}</h3>
<table>
	<thead>
		<th>Key</th>
		<th>Type</th>
		<th>Default</th>
		<th>Description</th>
		{{- if $hasExampleColumn }}
		<th>Example</th>
		{{- end }}
	</thead>
	<tbody>
	{{- range .Sections.DefaultSection.SectionItems }}
	<tr>
		<td>{{ template "chart.valueKeyColumnRenderHtml" . }}</td>
		<td>{{ template "chart.valueTypeColumnRenderHtml" . }}</td>
		<td>{{ template "chart.valueDefaultColumnRenderHtml" . }}</td>
		<td>{{ template "chart.valueDescriptionColumnRenderHtml" . }}</td>
		{{- if $hasExampleColumn }}
		<td>{{ template "chart.valueExampleColumnRenderHtml" . }}</td>
		{{- end }}
	</tr>
	{{- end }}
	</tbody>
</table>
{{ end }}
{{ else }}
<table>
	<thead>
		<th>Key</th>
		<th>Type</th>
		<th>Default</th>
		<th>Description</th>
		{{- if $.HasExampleColumn }}
		<th>Example</th>
		{{- end }}
	</thead>
	<tbody>
	{{- range .Values }}
		<tr>
			<td>{{ template "chart.valueKeyColumnRenderHtml" . }}</td>
			<td>{{ template "chart.valueTypeColumnRenderHtml" . }}</td>
			<td>{{ template "chart.valueDefaultColumnRenderHtml" . }}</td>
			<td>{{ template "chart.valueDescriptionColumnRenderHtml" . }}</td>
			{{- if $.HasExampleColumn }}
			<td>{{ template "chart.valueExampleColumnRenderHtml" . }}</td>
			{{- end }}
		</tr>
	{{- end }}
	</tbody>
</table>
{{ end }}
{{ end }}

{{ define "chart.valuesSectionHtml" }}
{{ if .Sections }}
{{ template "chart.valuesHeader" . }}
{{ template "chart.valuesTableHtml" . }}
{{ end }}
{{ end }}
		`)

	// TODO: Remove this block and rename `chart.valueDefaultColumnRender` to `chart.valueDefaultColumnRenderHtml` in the future
	valuesSectionBuilder.WriteString(`{{ define "chart.valueDefaultColumnRenderHtml" }}`)
	valuesSectionBuilder.WriteString(`{{ template "chart.valueDefaultColumnRender" . }}`)
	valuesSectionBuilder.WriteString("{{ end }}")

	return valuesSectionBuilder.String()
}

func getExtraTemplates() string {
	extrasBuilder := strings.Builder{}
	extrasBuilder.WriteString(`{{ define "chart.extras" }}`)
	extrasBuilder.WriteString("{{ range .Extras }}\n")
	extrasBuilder.WriteString("### {{ .Title }}\n")
	extrasBuilder.WriteString("{{ .MarkDown }}\n\n")
	extrasBuilder.WriteString("{{ end }}")
	extrasBuilder.WriteString("{{ end }}")

	return extrasBuilder.String()
}

func getHelmDocsVersionTemplates() string {
	versionSectionBuilder := strings.Builder{}
	versionSectionBuilder.WriteString(`{{ define "helm-docs.version" }}{{ if .HelmDocsVersion }}{{ .HelmDocsVersion }}{{ end }}{{ end }}`)
	versionSectionBuilder.WriteString(`{{ define "helm-docs.versionFooter" }}`)
	versionSectionBuilder.WriteString("{{ if or .HelmDocsVersion .SkipFooterVersion }}\n")
	versionSectionBuilder.WriteString("----------------------------------------------\n")
	versionSectionBuilder.WriteString("Autogenerated from chart metadata using ")
	versionSectionBuilder.WriteString("{{ if .SkipFooterVersion }}[helm-docs](https://github.com/norwoodj/helm-docs){{ else }}")
	versionSectionBuilder.WriteString("[helm-docs v{{ .HelmDocsVersion }}](https://github.com/norwoodj/helm-docs/releases/v{{ .HelmDocsVersion }}){{ end }}")
	versionSectionBuilder.WriteString("{{ end }}")
	versionSectionBuilder.WriteString("{{ end }}")

	return versionSectionBuilder.String()
}

func readTemplateFiles(chartDirectory string, chartSearchRoot string, templateFiles []string) ([]string, bool, error) {
	templateFilesForChart := make([]string, 0)

	var templateNotFound bool

	for _, templateFile := range templateFiles {
		var fullTemplatePath string

		if util.IsRelativePath(templateFile) {
			fullTemplatePath = filepath.Join(chartSearchRoot, templateFile)
		} else if util.IsBaseFilename(templateFile) {
			fullTemplatePath = filepath.Join(chartDirectory, templateFile)
		} else {
			fullTemplatePath = templateFile
		}

		if _, err := os.Stat(fullTemplatePath); os.IsNotExist(err) {
			if viper.GetBool("require-template-files") {
				return nil, false, fmt.Errorf("missing required template file: %w", err)
			}
			log.Debugf("Did not find template file %s for chart %s", templateFile, chartDirectory)

			templateNotFound = true
			continue
		}

		templateFilesForChart = append(templateFilesForChart, fullTemplatePath)
	}

	if len(templateFilesForChart) > 0 && viper.GetBool("skip-missing-templates") {
		templateNotFound = false
	}

	log.Debugf("Using template files %s for chart %s", templateFilesForChart, chartDirectory)
	allTemplateContents := make([]string, 0, len(templateFilesForChart))
	for _, templateFileForChart := range templateFilesForChart {
		templateContents, err := os.ReadFile(templateFileForChart)
		if err != nil {
			return nil, false, err
		}
		allTemplateContents = append(allTemplateContents, string(templateContents))
	}

	return allTemplateContents, templateNotFound, nil
}

func builtinTemplates(badgeStyle string) []string {
	return []string{
		getNameTemplate(),
		getHeaderTemplate(),
		getDeprecatedTemplate(),
		getAppVersionTemplate(badgeStyle),
		getBadgesTemplates(),
		getDescriptionTemplate(),
		getVersionTemplates(badgeStyle),
		getTypeTemplate(badgeStyle),
		getSourceLinkTemplates(),
		getRequirementsTableTemplates(),
		getValuesTableTemplates(),
		getHomepageTemplate(),
		getMaintainersTemplate(),
		getHelmDocsVersionTemplates(),
		getExtraTemplates(),
	}
}

// Parse into the shared set of named templates without replacing the document body.
func appendTemplate(t *template.Template, content string) error {
	part, err := t.New(t.Name()).Parse(content)
	if err != nil {
		return err
	}
	t.Root.Nodes = append(t.Root.Nodes, part.Root.Nodes...)
	return nil
}

func parseTemplateFiles(t *template.Template, contents []string) error {
	// Preserve whitespace trimming and variable scope across existing file boundaries.
	if _, err := t.Parse(strings.Join(contents, "")); err == nil || len(contents) < 2 {
		return err
	}

	// Separate parses let later files redefine blocks.
	for _, content := range contents {
		if err := appendTemplate(t, content); err != nil {
			return err
		}
	}
	return nil
}

func newChartDocumentationTemplate(chartDocumentationInfo helm.ChartDocumentationInfo, chartSearchRoot string, templateFiles []string, badgeStyle string) (*template.Template, error) {
	documentationTemplate := template.New(chartDocumentationInfo.ChartDirectory)
	documentationTemplate.Funcs(util.FuncMap())
	documentationTemplate.Funcs(template.FuncMap{
		"include":                 includeFun(documentationTemplate),
		"escapeMarkdownTableCell": markdownTableEscaper.Replace,
	})
	contents, useDefault, err := readTemplateFiles(chartDocumentationInfo.ChartDirectory, chartSearchRoot, templateFiles)
	if err != nil {
		return nil, err
	}

	for _, t := range builtinTemplates(badgeStyle) {
		_, err := documentationTemplate.Parse(t)
		if err != nil {
			return nil, err
		}
	}
	documentationTemplate.Delims(viper.GetString("template-left-delimiter"), viper.GetString("template-right-delimiter"))
	if err := parseTemplateFiles(documentationTemplate, contents); err != nil {
		return nil, err
	}
	if useDefault {
		if err := appendTemplate(documentationTemplate.Delims("", ""), defaultDocumentationTemplate); err != nil {
			return nil, err
		}
	}

	if len(templateFiles) > 0 && parse.IsEmptyTree(documentationTemplate.Root) {
		log.Warnf("Loaded template files for chart %s have no document body (empty or only named definitions); rendered output will be empty", chartDocumentationInfo.ChartDirectory)
	}

	return documentationTemplate, nil
}
