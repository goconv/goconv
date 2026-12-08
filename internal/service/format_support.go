package service

import v1 "github.com/goconv/goconv/api/v1"

// SupportedFormatsInfo is generated from the same registry used to validate
// and dispatch conversions, so advertised and executable directions cannot
// drift apart.
func SupportedFormatsInfo() *v1.FormatsInfo {
	info := &v1.FormatsInfo{
		Categories: make([]v1.CategoryInfo, 0, len(categoryOrder)),
		Formats:    make([]v1.SourceFormatInfo, 0, len(formatDefinitions)+1),
	}

	for _, category := range categoryOrder {
		categoryInfo := v1.CategoryInfo{Name: string(category)}
		targetSeen := make(map[string]struct{})

		for _, definition := range formatDefinitions {
			if definition.category != category {
				continue
			}
			categoryInfo.Sources = append(categoryInfo.Sources, definition.extension)
			categoryInfo.Sources = append(categoryInfo.Sources, definition.aliases...)

			targets := targetsBySource[definition.extension]
			info.Formats = append(info.Formats, v1.SourceFormatInfo{
				Source:   definition.extension,
				Category: string(category),
				Targets:  append([]string(nil), targets...),
			})
			for _, alias := range definition.aliases {
				info.Formats = append(info.Formats, v1.SourceFormatInfo{
					Source:   alias,
					Category: string(category),
					Targets:  append([]string(nil), targets...),
				})
			}
			for _, target := range targets {
				if _, exists := targetSeen[target]; exists {
					continue
				}
				targetSeen[target] = struct{}{}
				categoryInfo.Targets = append(categoryInfo.Targets, target)
			}
		}
		info.Categories = append(info.Categories, categoryInfo)
	}

	return info
}
