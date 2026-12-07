package factory

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestIntPtrToInt64Ptr(t *testing.T) {
	if got := IntPtrToInt64Ptr(nil); got != nil {
		t.Errorf("IntPtrToInt64Ptr(nil) = %v, want nil", *got)
	}

	for _, v := range []int{0, 500, -1} {
		got := IntPtrToInt64Ptr(&v)
		if got == nil || *got != int64(v) {
			t.Errorf("IntPtrToInt64Ptr(&%d) = %v, want %d", v, got, v)
		}
	}
}

func TestInt64ToPtr(t *testing.T) {
	tests := map[string]struct {
		in   types.Int64
		want *int
	}{
		"null":    {in: types.Int64Null(), want: nil},
		"unknown": {in: types.Int64Unknown(), want: nil},
		"zero":    {in: types.Int64Value(0), want: ptr(0)},
		"value":   {in: types.Int64Value(500), want: ptr(500)},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got := Int64ToPtr(tt.in)
			switch {
			case tt.want == nil && got != nil:
				t.Errorf("got %d, want nil", *got)
			case tt.want != nil && (got == nil || *got != *tt.want):
				t.Errorf("got %v, want %d", got, *tt.want)
			}
		})
	}
}

func ptr(i int) *int {
	return &i
}
