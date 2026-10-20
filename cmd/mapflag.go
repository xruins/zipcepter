package cmd

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// mappingStartPattern matches the beginning of a mapping such as `jpg,png:jxl=`.
var mappingStartPattern = regexp.MustCompile(`^[^\s,:=]+(,[^\s,:=]+)*:[^\s,:=]+=`)

// mapFlag is a pflag.Value for `--map`.
// Unlike pflag's stringToString, it doesn't split values by commas blindly,
// so that both keys (`jpg,png:jxl`) and commands may contain commas and `=`.
// The flag may be repeated, and multiple mappings may also be joined with commas:
//
//	-m 'jpg,png:jxl=cjxl -q 100 - -,wav:flac=flac -c -8 -'
type mapFlag struct {
	value   *map[string]string
	changed bool
}

func newMapFlag(p *map[string]string) *mapFlag {
	return &mapFlag{value: p}
}

func (m *mapFlag) Set(val string) error {
	mappings, err := splitMappings(val)
	if err != nil {
		return err
	}
	if !m.changed || *m.value == nil {
		*m.value = make(map[string]string, len(mappings))
	}
	for _, kv := range mappings {
		(*m.value)[kv[0]] = kv[1]
	}
	m.changed = true
	return nil
}

func (m *mapFlag) Type() string {
	return "mapping"
}

func (m *mapFlag) String() string {
	if m.value == nil || len(*m.value) == 0 {
		return "[]"
	}
	pairs := make([]string, 0, len(*m.value))
	for k, v := range *m.value {
		pairs = append(pairs, k+"="+v)
	}
	sort.Strings(pairs)
	return "[" + strings.Join(pairs, " ") + "]"
}

// splitMappings splits a `--map` value into key/command pairs.
// A comma after a command starts a new mapping only when it's followed by `exts:ext=`.
func splitMappings(val string) ([][2]string, error) {
	var ret [][2]string
	rest := val
	for rest != "" {
		start := mappingStartPattern.FindString(rest)
		if start == "" {
			return nil, fmt.Errorf("%q must be formatted as `ext[,ext...]:ext=command`", rest)
		}
		key := strings.TrimSuffix(start, "=")
		rest = rest[len(start):]

		end := len(rest)
		for i := 0; i < len(rest); i++ {
			if rest[i] == ',' && mappingStartPattern.MatchString(rest[i+1:]) {
				end = i
				break
			}
		}
		ret = append(ret, [2]string{key, rest[:end]})
		rest = strings.TrimPrefix(rest[end:], ",")
	}
	return ret, nil
}
