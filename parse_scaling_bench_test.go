package query

import (
	"strconv"
	"strings"
	"testing"
)

func BenchmarkParseOptionScaling(b *testing.B) {
	const input = "name=foo&age=18&status=active&_limit=20"
	for _, keys := range []int{0, 5, 20, 100} {
		// Static options are constructed once, as they would be at startup.
		opts := make([]OptionQuery, 0, keys*3)
		for i := 0; i < keys; i++ {
			key := "field" + strconv.Itoa(i)
			opts = append(opts,
				WithKeyType(key, ValueTypeNumber),
				WithKeyOperator(key, OperatorEq),
				WithKeyAlias("alias"+strconv.Itoa(i), key),
			)
		}
		b.Run(strconv.Itoa(keys)+"_configured_keys", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				benchQuery, benchErr = Parse(input, opts...)
				if benchErr != nil {
					b.Fatal(benchErr)
				}
			}
		})
		b.Run(strconv.Itoa(keys)+"_reusable_parser", func(b *testing.B) {
			p := NewParser(opts...)
			b.ReportAllocs()
			for b.Loop() {
				benchQuery, benchErr = p.Parse(input)
				if benchErr != nil {
					b.Fatal(benchErr)
				}
			}
		})
	}
}

func BenchmarkParseRequestOptions(b *testing.B) {
	makeOptions := func() []OptionQuery {
		return []OptionQuery{
			WithDefaultLimit(20),
			WithKeyAlias("q", "name", "size", "_limit"),
			WithKey("name", KeyOperator(OperatorILike),
				KeyValueTransform(func(v string) string { return "%" + v + "%" }),
				KeyCommaSplit()),
			WithKeyType("age", ValueTypeNumber),
			WithKeyDefault("status", "active"),
		}
	}
	const input = "q=foo,bar&age[gte]=18&size=20&_sort=-age&_fields=id,name"
	b.Run("reusable_parser", func(b *testing.B) {
		p := NewParser(makeOptions()...)
		b.ReportAllocs()
		for b.Loop() {
			benchQuery, benchErr = p.Parse(input)
			if benchErr != nil {
				b.Fatal(benchErr)
			}
		}
	})
	for _, rebuild := range []bool{false, true} {
		name := "prebuilt_options"
		if rebuild {
			name = "options_per_request"
		}
		b.Run(name, func(b *testing.B) {
			opts := makeOptions()
			b.ReportAllocs()
			for b.Loop() {
				if rebuild {
					opts = makeOptions()
				}
				benchQuery, benchErr = Parse(input, opts...)
				if benchErr != nil {
					b.Fatal(benchErr)
				}
			}
		})
	}
}

func BenchmarkParseInputScaling(b *testing.B) {
	for _, size := range []int{16, 64, 256, 1024, 4096} {
		for _, kind := range []string{"nested", "empty_pairs"} {
			input := strings.Repeat("&", size)
			if kind == "nested" {
				input = strings.Repeat("(", size) + "a=1" + strings.Repeat(")", size)
			}
			b.Run(kind+"/"+strconv.Itoa(size), func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					benchQuery, benchErr = Parse(input)
					if benchErr != nil {
						b.Fatal(benchErr)
					}
				}
			})
		}
	}
}
