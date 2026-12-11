package standing

import (
	"errors"
	"fmt"

	"github.com/JaimeStill/spike-access-model/dataset"
)

const usage = `usage: dataset <size>

Loads the generated data into the database dataset_<size>, replacing it.
Sizes: 2k, 20k, 100k, 1m, the number of documents.`

type target struct {
	size    dataset.Size
	name    string
	working string
}

var targets = map[string]target{
	"2k":   {dataset.Docs2K, "dataset_2k", "dataset_2k_loading"},
	"20k":  {dataset.Docs20K, "dataset_20k", "dataset_20k_loading"},
	"100k": {dataset.Docs100K, "dataset_100k", "dataset_100k_loading"},
	"1m":   {dataset.Docs1M, "dataset_1m", "dataset_1m_loading"},
}

func parse(args []string) (target, error) {
	if len(args) != 1 {
		return target{}, errors.New("dataset: name one size")
	}
	t, ok := targets[args[0]]
	if !ok {
		return target{}, fmt.Errorf("dataset: unknown size %q", args[0])
	}
	return t, nil
}
