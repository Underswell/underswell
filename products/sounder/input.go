package sounder

import (
	"encoding/json"
	"errors"
	"fmt"

	"underswell/internal/plan"
	"underswell/internal/product"
)

// DecodeInput reads the Sounder's input strictly: one object, no repeated key, exactly the version
// 1 and the context directory docs/context/.
func DecodeInput(raw []byte) error {
	var fields map[string]json.RawMessage
	if err := plan.DecodeStrict(raw, &fields); err != nil {
		return err
	}
	if len(fields) != 2 || string(fields["version"]) != "1" || string(fields["context"]) != "\""+ContextDir+"\"" {
		return errors.New("the Sounder input is exactly version 1 and context docs/context/")
	}
	return nil
}

// TaskInput registers the Sounder's required task input; its one step writes the context only.
func TaskInput() *product.TaskInput {
	return &product.TaskInput{
		Decode: DecodeInput,
		Writes: func(raw []byte, step int) ([]string, error) {
			if err := DecodeInput(raw); err != nil {
				return nil, err
			}
			if step != 0 {
				return nil, fmt.Errorf("invalid Sounder step %d; want 0", step)
			}
			return []string{ContextDir}, nil
		},
	}
}
