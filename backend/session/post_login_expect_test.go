package session

import (
	"context"
	"reflect"
	"testing"
	"time"
)

func TestPostLoginExpectSendsEnterAsSeparateWrite(t *testing.T) {
	output := newPostLoginOutputBuffer()
	output.Append([]byte("menu> "))

	var writes []string
	err := runPostLoginExpectAutomation(context.Background(), postLoginExpectAutomationConfig{
		Steps:          []PostLoginExpectStep{{Expect: "menu>", Send: "9", Enter: true}},
		Output:         output,
		DefaultTimeout: time.Second,
		Send: func(data []byte) error {
			writes = append(writes, string(data))
			return nil
		},
	})
	if err != nil {
		t.Fatalf("automation failed: %v", err)
	}
	if want := []string{"9", "\r"}; !reflect.DeepEqual(writes, want) {
		t.Fatalf("writes = %q, want %q", writes, want)
	}
}

func TestPostLoginExpectEnterOnlyAndTextOnly(t *testing.T) {
	cases := []struct {
		name string
		step PostLoginExpectStep
		want []string
	}{
		{"enter only", PostLoginExpectStep{Send: "", Enter: true}, []string{"\r"}},
		{"text only", PostLoginExpectStep{Send: "abc"}, []string{"abc"}},
		{"nothing", PostLoginExpectStep{}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var writes []string
			err := runPostLoginExpectAutomation(context.Background(), postLoginExpectAutomationConfig{
				Steps:          []PostLoginExpectStep{tc.step},
				DefaultTimeout: time.Second,
				Send: func(data []byte) error {
					writes = append(writes, string(data))
					return nil
				},
			})
			if err != nil {
				t.Fatalf("automation failed: %v", err)
			}
			if !reflect.DeepEqual(writes, tc.want) {
				t.Fatalf("writes = %q, want %q", writes, tc.want)
			}
		})
	}
}
