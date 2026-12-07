package main

import (
	"reflect"
	"testing"
)

func TestParseNodes(t *testing.T) {
	tests := []struct {
		name string
		xml  string
		want []node
	}{
		{
			name: "a button, a switch that is on and a description",
			xml: `<?xml version='1.0' encoding='UTF-8' standalone='yes' ?><hierarchy rotation="0">` +
				`<node index="0" text="Continue" checkable="false" checked="false" bounds="[109,1877][971,1983]" />` +
				`<node index="1" text="" checkable="true" checked="true" bounds="[781,833][917,917]" />` +
				`<node index="2" text="" content-desc="Navigate up" checkable="false" checked="false" bounds="[0,0][100,50]" /></hierarchy>`,
			want: []node{
				{text: "Continue", x: 540, y: 1930},
				{text: "", toggle: true, checked: true, x: 849, y: 875},
				{text: "Navigate up", x: 50, y: 25},
			},
		},
		{
			name: "an element without bounds is left out",
			xml:  `<node index="0" text="Not now" checkable="false" checked="false" />`,
		},
		{
			name: "nothing in the dump",
			xml:  `ERROR: could not get idle state.`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := parseNodes(tt.xml); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("parseNodes = %+v, want %+v", got, tt.want)
			}
		})
	}
}
