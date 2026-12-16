package syntax

import (
	"strings"
	"testing"
)

func BenchmarkParseModel(b *testing.B) {
	source := "*** Test Cases ***\n" + strings.Repeat("Example\n    Log    hello\n    FOR    ${i}    IN RANGE    3\n        Log    ${i}\n    END\n", 100)
	b.ReportAllocs()
	b.SetBytes(int64(len(source)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		doc, err := Parse(source)
		if err != nil {
			b.Fatal(err)
		}
		if _, err := BuildModel(doc); err != nil {
			b.Fatal(err)
		}
	}
}
