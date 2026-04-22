package manager

import (
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var (
	modelSizeRE      = regexp.MustCompile(`(?i)^\d+(?:\.\d+)?b$`)
	nonSlugRE        = regexp.MustCompile(`[^a-z0-9]+`)
	repeatedHyphenRE = regexp.MustCompile(`-+`)
)

func tokenizeModelName(modelPath string) ([]string, error) {
	rawTokens := strings.FieldsFunc(strings.TrimSuffix(filepath.Base(modelPath), filepath.Ext(modelPath)), func(r rune) bool {
		return r == '-'
	})
	if len(rawTokens) == 0 {
		return nil, fmt.Errorf("cannot derive display name from model filename: %s", filepath.Base(modelPath))
	}
	return rawTokens, nil
}

func baseNameTokenCount(rawTokens []string) int {
	for index, token := range rawTokens {
		if modelSizeRE.MatchString(token) {
			return index + 1
		}
	}
	return len(rawTokens)
}

func prettifyToken(token string) string {
	if modelSizeRE.MatchString(token) {
		return strings.TrimSuffix(strings.TrimSuffix(token, "b"), "B") + "B"
	}
	return strings.TrimSpace(token)
}

func formatCtxSuffix(ctxSize int) string {
	if ctxSize%1024 == 0 {
		return fmt.Sprintf("%dk", ctxSize/1024)
	}
	return fmt.Sprintf("%d", ctxSize)
}

func formatDisplayName(rawTokens []string, tokenCount int, ctxSize int) string {
	displayTokens := make([]string, 0, tokenCount)
	for _, token := range rawTokens[:tokenCount] {
		displayTokens = append(displayTokens, prettifyToken(token))
	}
	return fmt.Sprintf("%s %s", strings.Join(displayTokens, " "), formatCtxSuffix(ctxSize))
}

func assignDisplayNames(entries []generatedEntry) error {
	for index := range entries {
		entries[index].DisplayTokenCount = baseNameTokenCount(entries[index].RawTokens)
	}

	for {
		nameGroups := map[string][]int{}
		for index := range entries {
			displayName := formatDisplayName(entries[index].RawTokens, entries[index].DisplayTokenCount, entries[index].CtxSize)
			entries[index].DisplayName = displayName
			nameGroups[displayName] = append(nameGroups[displayName], index)
		}

		duplicateGroups := make([][]int, 0)
		for _, group := range nameGroups {
			if len(group) > 1 {
				duplicateGroups = append(duplicateGroups, group)
			}
		}
		if len(duplicateGroups) == 0 {
			return nil
		}

		progressMade := false
		for _, group := range duplicateGroups {
			for _, index := range group {
				if entries[index].DisplayTokenCount < len(entries[index].RawTokens) {
					entries[index].DisplayTokenCount++
					progressMade = true
				}
			}
		}
		if progressMade {
			continue
		}

		duplicateNames := make([]string, 0, len(duplicateGroups))
		for _, group := range duplicateGroups {
			duplicateNames = append(duplicateNames, entries[group[0]].DisplayName)
		}
		sort.Strings(duplicateNames)
		return fmt.Errorf("cannot derive unique display names from manifest: %s", strings.Join(duplicateNames, ", "))
	}
}

func buildModelID(modelPath string, ctxSize int) (string, error) {
	stem := strings.TrimSuffix(filepath.Base(modelPath), filepath.Ext(modelPath))
	slug := slugify(stem)
	if slug == "" {
		return "", fmt.Errorf("cannot derive model id from model filename: %s", filepath.Base(modelPath))
	}
	return fmt.Sprintf("%s-%s", slug, formatCtxSuffix(ctxSize)), nil
}

func slugify(value string) string {
	lowered := strings.ToLower(value)
	lowered = nonSlugRE.ReplaceAllString(lowered, "-")
	lowered = repeatedHyphenRE.ReplaceAllString(lowered, "-")
	return strings.Trim(lowered, "-")
}
