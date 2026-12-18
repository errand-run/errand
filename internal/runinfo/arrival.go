package runinfo

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/errand-run/errand/internal/means"
)

// ArrivalName: what a node of a scheduler said of itself as a run arrived there, in the run's directory ( ADR 0057 )
const ArrivalName = "node.json"

type Arrival struct {
	Facts  means.Facts `json:"facts"`
	Node   string      `json:"node"`             // its name, as the scheduler says it
	Unlike []string    `json:"unlike,omitempty"` // what its environment was made for, and is not there: the run did not start
}

func ReadArrival(leaf string) (Arrival, bool) {
	var a Arrival
	data, err := os.ReadFile(filepath.Join(leaf, ArrivalName))
	return a, err == nil && json.Unmarshal(data, &a) == nil
}
