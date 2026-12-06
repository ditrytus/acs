package eventlog

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"testing"
)

type thing struct {
	Name  string         `json:"name"`
	Count int            `json:"count,omitempty"`
	Data  map[string]int `json:"data,omitempty"`
}

func init() { RegisterData[thing]("test.thing") }

func TestALineReadsAsAWholeJSONDocumentDoes(t *testing.T) {
	const head = `"specversion":"1.0","type":"` + TypePrefix + `test.thing","time":"2026-01-02T09:00:00Z","sequence":"0000000001"`
	lines := map[string]string{
		"as the log writes it":      `{` + head + `,"data":{"name":"a","count":2}}`,
		"with space after it":       `{` + head + `,"data":{"name":"a"} }` + " \r\n",
		"a data member in the data": `{` + head + `,"data":{"name":"a","data":{"x":1}}}`,
		"the key inside a string":   `{` + head + `,"subject":",\"data\":","data":{"name":",\"data\":"}}`,
		"data before other members": `{` + head + `,"data":{"name":"a"},"actor":"human"}`,
		"data twice":                `{` + head + `,"data":{"name":"a"},"data":{"count":3}}`,
		"data with an escaped key":  `{` + head + `,"d\u0061ta":{"name":"a"},"data":{"count":3}}`,
		"data in another case":      `{` + head + `,"Data":{"name":"a"},"data":{"count":3}}`,
		"data first":                `{"data":{"name":"a"},` + head + `}`,
		"a space before the colon":  `{` + head + `,"data" :{"name":"a"}}`,
		"null data":                 `{` + head + `,"data":null}`,
		"no data":                   `{` + head + `}`,
		"data that does not fit":    `{` + head + `,"data":{"name":7}}`,
		"data of another shape":     `{` + head + `,"data":[1,2]}`,
		"an unknown type":           `{"type":"` + TypePrefix + `test.unknown","data":{"name":"a"}}`,
		"broken data":               `{` + head + `,"data":{"name":}}`,
		"broken members":            `{"type":,"data":{}}`,
		"a line cut short":          `{` + head + `,"data":{"name":"a"}`,
		"no object":                 `,"data":}`,
	}
	for name, line := range lines {
		var want Event
		wantErr := json.Unmarshal([]byte(line), &want)
		got, err := parseLine([]byte(line))
		if (err == nil) != (wantErr == nil) || err != nil && err.Error() != wantErr.Error() {
			t.Errorf("%s: error %v, want %v", name, err, wantErr)
			continue
		}
		if err != nil {
			continue
		}
		var gotData, wantData thing
		gotDataErr, wantDataErr := got.DecodeData(&gotData), want.DecodeData(&wantData)
		if !reflect.DeepEqual(gotData, wantData) || (gotDataErr == nil) != (wantDataErr == nil) {
			t.Errorf("%s: data %+v (%v), want %+v (%v)", name, gotData, gotDataErr, wantData, wantDataErr)
		}
		got.kept = nil
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: event %+v, want %+v", name, got, want)
		}
	}
}

func TestDecodeDataIntoAnotherTypeParsesTheData(t *testing.T) {
	e, err := parseLine([]byte(`{"type":"` + TypePrefix + `test.thing","data":{"name":"a","count":2}}`))
	if err != nil {
		t.Fatal(err)
	}
	var other struct {
		Count int `json:"count"`
	}
	if err := e.DecodeData(&other); err != nil || other.Count != 2 {
		t.Errorf("another type: %+v, %v", other, err)
	}
}

func TestAnAddedEventKeepsNoValueOfItsOldData(t *testing.T) {
	read, err := parseLine([]byte(`{"type":"` + TypePrefix + `test.thing","data":{"name":"old"}}`))
	if err != nil {
		t.Fatal(err)
	}
	read.Data = json.RawMessage(`{"name":7}`)
	log := Open(filepath.Join(t.TempDir(), "BOARD.log"))
	if err := log.Create(); err != nil {
		t.Fatal(err)
	}
	added, err := log.Transact(func([]Event) ([]Event, error) { return []Event{read}, nil })
	if err != nil {
		t.Fatal(err)
	}
	var d thing
	if err := added[0].DecodeData(&d); err == nil || d.Name == "old" {
		t.Errorf("data of the added event: %+v, %v, want the error of the new data", d, err)
	}
}
