package document

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	log "github.com/sirupsen/logrus"
	"github.com/spf13/viper"
	"go.yaml.in/yaml/v3"

	"github.com/norwoodj/helm-docs/pkg/helm"
)

type valueRow struct {
	Key                string
	Type               string
	NotationType       string
	AutoDefault        string
	Default            string
	AutoDescription    string
	Description        string
	Example            string
	Section            string
	Column             int
	LineNumber         int
	Dependency         string
	IsGlobal           bool
	IsDefaultGenerated bool
}

type chartTemplateData struct {
	helm.ChartDocumentationInfo
	HelmDocsVersion    string
	Values             []valueRow
	HasExampleColumn   bool
	HasConditionColumn bool
	Sections           sections
	Extras             []extra
	Files              files
	SkipVersionFooter  bool
	SkipFooterVersion  bool
}

type sections struct {
	DefaultSection section
	Sections       []section
}

type section struct {
	SectionName      string
	SectionItems     []valueRow
	HasExampleColumn bool
}

type extra struct {
	Title    string
	MarkDown string
}

func sortValueRowsByOrder(valueRows []valueRow, sortOrder string) {
	sort.Slice(valueRows, func(i, j int) bool {
		// Globals sort above non-globals.
		if valueRows[i].IsGlobal != valueRows[j].IsGlobal {
			return valueRows[i].IsGlobal
		}

		// Group by dependency for non-globals.
		if !valueRows[i].IsGlobal && !valueRows[j].IsGlobal {
			// Values for the main chart sort above values for dependencies.
			if (valueRows[i].Dependency == "") != (valueRows[j].Dependency == "") {
				return valueRows[i].Dependency == ""
			}

			// Group dependency values together.
			if valueRows[i].Dependency != valueRows[j].Dependency {
				return valueRows[i].Dependency < valueRows[j].Dependency
			}
		}

		// Sort the remaining values within the same section using the configured sort order.
		switch sortOrder {
		case FileSortOrder:
			if valueRows[i].LineNumber == valueRows[j].LineNumber {
				return valueRows[i].Column < valueRows[j].Column
			}
			return valueRows[i].LineNumber < valueRows[j].LineNumber
		case AlphaNumSortOrder:
			return valueRows[i].Key < valueRows[j].Key
		default:
			panic("cannot get here")
		}
	})
}

func sortValueRows(valueRows []valueRow) {
	sortOrder := viper.GetString("sort-values-order")

	if sortOrder != FileSortOrder && sortOrder != AlphaNumSortOrder {
		log.Warnf("Invalid sort order provided %s, defaulting to %s", sortOrder, AlphaNumSortOrder)
		sortOrder = AlphaNumSortOrder
	}

	sortValueRowsByOrder(valueRows, sortOrder)
}

func sortSectionedValueRows(sectionedValueRows sections) {
	sortOrder := viper.GetString("sort-values-order")
	sortSectionsOrder := viper.GetString("sort-sections-order")

	if sortOrder != FileSortOrder && sortOrder != AlphaNumSortOrder {
		log.Warnf("Invalid sort order provided %s, defaulting to %s", sortOrder, AlphaNumSortOrder)
		sortOrder = AlphaNumSortOrder
	}

	if sortSectionsOrder != FileSortOrder && sortSectionsOrder != AlphaNumSortOrder {
		log.Warnf("Invalid sections sort order provided %s, defaulting to %s", sortSectionsOrder, AlphaNumSortOrder)
		sortSectionsOrder = AlphaNumSortOrder
	}

	if sortSectionsOrder == AlphaNumSortOrder {
		sort.Slice(sectionedValueRows.Sections, func(i, j int) bool {
			return sectionedValueRows.Sections[i].SectionName < sectionedValueRows.Sections[j].SectionName
		})
	}

	sortValueRowsByOrder(sectionedValueRows.DefaultSection.SectionItems, sortOrder)

	for _, section := range sectionedValueRows.Sections {
		sortValueRowsByOrder(section.SectionItems, sortOrder)
	}
}

func getUnsortedValueRows(document *yaml.Node, descriptions map[string]helm.ChartValueDescription, ignoreNonDescriptions bool) ([]valueRow, error) {
	// Handle empty values file case.
	if document.Kind == 0 {
		return nil, nil
	}

	if document.Kind != yaml.DocumentNode {
		return nil, fmt.Errorf("invalid node kind supplied: %d", document.Kind)
	}

	if document.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("values file must resolve to a map (was %d)", document.Content[0].Kind)
	}

	return createValueRowsFromField("", nil, document.Content[0], descriptions, valueRowOptions{
		documentLeafNodes:     true,
		inheritSections:       viper.GetBool("inherit-sections"),
		omitParentDefaults:    viper.GetBool("omit-parent-defaults"),
		renderNullDefaults:    viper.GetBool("render-null-defaults"),
		ignoreNonDescriptions: ignoreNonDescriptions,
	})
}

func getSectionedValueRows(valueRows []valueRow) sections {
	var valueRowsSectionSorted sections
	valueRowsSectionSorted.DefaultSection = section{
		SectionName:  "Other Values",
		SectionItems: []valueRow{},
	}

	for _, row := range valueRows {
		if row.Section == "" {
			valueRowsSectionSorted.DefaultSection.SectionItems = append(valueRowsSectionSorted.DefaultSection.SectionItems, row)
			valueRowsSectionSorted.DefaultSection.HasExampleColumn = valueRowsSectionSorted.DefaultSection.HasExampleColumn || row.Example != ""
			continue
		}

		containsSection := false
		for i, section := range valueRowsSectionSorted.Sections {
			if section.SectionName == row.Section {
				containsSection = true
				valueRowsSectionSorted.Sections[i].SectionItems = append(valueRowsSectionSorted.Sections[i].SectionItems, row)
				valueRowsSectionSorted.Sections[i].HasExampleColumn = section.HasExampleColumn || row.Example != ""
				break
			}
		}

		if !containsSection {
			valueRowsSectionSorted.Sections = append(valueRowsSectionSorted.Sections, section{
				SectionName:      row.Section,
				SectionItems:     []valueRow{row},
				HasExampleColumn: row.Example != "",
			})
		}
	}

	return valueRowsSectionSorted
}

func getChartTemplateData(info helm.ChartDocumentationInfo, helmDocsVersion string, dependencyValues []DependencyValues, skipVersionFooter bool) (chartTemplateData, error) {
	ignoreNonDescriptions := viper.GetBool("ignore-non-descriptions")
	valuesTableRows, err := getUnsortedValueRows(info.ChartValues, info.ChartValuesDescriptions, ignoreNonDescriptions)
	if err != nil {
		return chartTemplateData{}, err
	}

	if ignoreNonDescriptions {
		valuesTableRows = removeRowsWithoutDescription(valuesTableRows)
	}

	if len(dependencyValues) > 0 {
		seenGlobalKeys := make(map[string]bool)
		for i, row := range valuesTableRows {
			if strings.HasPrefix(row.Key, "global.") {
				valuesTableRows[i].IsGlobal = true
				seenGlobalKeys[row.Key] = true
			}
		}

		for _, dep := range dependencyValues {
			// Dependency rows are not filtered by --ignore-non-descriptions.
			depValuesTableRows, err := getUnsortedValueRows(dep.ChartValues, dep.ChartValuesDescriptions, false)
			if err != nil {
				return chartTemplateData{}, err
			}

			for _, row := range depValuesTableRows {
				if row.Key == "global" || strings.HasPrefix(row.Key, "global.") {
					if seenGlobalKeys[row.Key] {
						continue
					}
					row.IsGlobal = true
					seenGlobalKeys[row.Key] = true
				} else {
					row.Key = dep.Prefix + "." + row.Key
				}

				row.Dependency = dep.Prefix
				valuesTableRows = append(valuesTableRows, row)
			}
		}
	}

	sortValueRows(valuesTableRows)
	valueRowsSectionSorted := getSectionedValueRows(valuesTableRows)
	sortSectionedValueRows(valueRowsSectionSorted)

	files, err := getFiles(info.ChartDirectory)
	if err != nil {
		return chartTemplateData{}, err
	}

	var extras []extra
	for title, markdown := range info.Extras {
		extras = append(extras, extra{Title: title, MarkDown: markdown})
	}
	slices.SortFunc(extras, func(a, b extra) int {
		return strings.Compare(a.Title, b.Title)
	})

	return chartTemplateData{
		ChartDocumentationInfo: info,
		HelmDocsVersion:        helmDocsVersion,
		Values:                 valuesTableRows,
		HasExampleColumn:       slices.ContainsFunc(valuesTableRows, func(row valueRow) bool { return row.Example != "" }),
		HasConditionColumn:     slices.ContainsFunc(info.Dependencies, func(dep helm.ChartRequirementsItem) bool { return dep.Condition != "" }),
		Extras:                 extras,
		Sections:               valueRowsSectionSorted,
		Files:                  files,
		SkipVersionFooter:      skipVersionFooter,
		SkipFooterVersion:      viper.GetBool("skip-footer-version"),
	}, nil
}

func removeRowsWithoutDescription(valuesTableRows []valueRow) []valueRow {
	var valuesTableRowsWithoutDescription []valueRow
	for i := range valuesTableRows {
		if isRowVisible(valuesTableRows[i], true) {
			valuesTableRowsWithoutDescription = append(valuesTableRowsWithoutDescription, valuesTableRows[i])
		}
	}
	return valuesTableRowsWithoutDescription
}
