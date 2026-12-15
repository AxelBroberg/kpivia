package content

import (
	"errors"
	"strings"
	"testing"
)

const qid = "0190f2f0-0000-7000-8000-000000000001"

func TestValidateDashboard(t *testing.T) {
	ok := `{"schemaVersion":1,"tabs":[{"id":"t1","name":"Overview"}],"cards":[
	  {"id":"a","tab":"t1","type":"question","questionId":"` + qid + `","x":0,"y":0,"w":6,"h":4},
	  {"id":"b","tab":"t1","type":"text","markdown":"# Hi","x":6,"y":0,"w":6,"h":2}]}`
	cases := map[string]struct {
		def  string
		fail bool
	}{
		"valid":             {ok, false},
		"empty cards":       {`{"schemaVersion":1,"tabs":[{"id":"t","name":"A"}],"cards":[]}`, false},
		"no schemaVersion":  {`{"tabs":[{"id":"t","name":"A"}],"cards":[]}`, true},
		"no tabs":           {`{"schemaVersion":1,"tabs":[],"cards":[]}`, true},
		"duplicate tab":     {`{"schemaVersion":1,"tabs":[{"id":"t","name":"A"},{"id":"t","name":"B"}],"cards":[]}`, true},
		"unknown tab":       {`{"schemaVersion":1,"tabs":[{"id":"t","name":"A"}],"cards":[{"id":"a","tab":"x","type":"text","x":0,"y":0,"w":1,"h":1}]}`, true},
		"off grid":          {`{"schemaVersion":1,"tabs":[{"id":"t","name":"A"}],"cards":[{"id":"a","tab":"t","type":"text","x":8,"y":0,"w":6,"h":1}]}`, true},
		"zero size":         {`{"schemaVersion":1,"tabs":[{"id":"t","name":"A"}],"cards":[{"id":"a","tab":"t","type":"text","x":0,"y":0,"w":0,"h":1}]}`, true},
		"bad question id":   {`{"schemaVersion":1,"tabs":[{"id":"t","name":"A"}],"cards":[{"id":"a","tab":"t","type":"question","questionId":"nope","x":0,"y":0,"w":2,"h":2}]}`, true},
		"unknown type":      {`{"schemaVersion":1,"tabs":[{"id":"t","name":"A"}],"cards":[{"id":"a","tab":"t","type":"iframe","x":0,"y":0,"w":2,"h":2}]}`, true},
		"duplicate card":    {`{"schemaVersion":1,"tabs":[{"id":"t","name":"A"}],"cards":[{"id":"a","tab":"t","type":"text","x":0,"y":0,"w":2,"h":2},{"id":"a","tab":"t","type":"text","x":2,"y":0,"w":2,"h":2}]}`, true},
		"markdown too long": {`{"schemaVersion":1,"tabs":[{"id":"t","name":"A"}],"cards":[{"id":"a","tab":"t","type":"text","markdown":"` + strings.Repeat("x", MaxCardMarkdownRunes+1) + `","x":0,"y":0,"w":2,"h":2}]}`, true},
		"wrong field types": {`{"schemaVersion":1,"tabs":"x","cards":[]}`, true},
	}
	for name, c := range cases {
		err := ValidateDashboard([]byte(c.def))
		if c.fail && !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: want ErrInvalid, got %v", name, err)
		}
		if !c.fail && err != nil {
			t.Errorf("%s: unexpected error %v", name, err)
		}
	}
}
