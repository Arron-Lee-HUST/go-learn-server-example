package testinglab

import "testing"

func BenchmarkCalculatorAdd(b *testing.B) {
	calculator := Calculator{}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = calculator.Add(i, i+1)
	}
}
