package installcli

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"unicode/utf8"
)

// editInsecure adds or removes a host in a daemon.json document.
func editInsecure(doc []byte, host string, on bool) ([]byte, error) {
	hosts, err := insecureOf(doc)
	if err != nil {
		return nil, err
	}

	settings := make(map[string]any)
	if len(bytes.TrimSpace(doc)) != 0 {
		decoder := json.NewDecoder(bytes.NewReader(doc))
		decoder.UseNumber()
		if err := decoder.Decode(&settings); err != nil {
			return nil, err
		}
	}

	hosts = slices.Compact(hosts)
	index, found := slices.BinarySearch(hosts, host)
	if on && !found {
		hosts = slices.Insert(hosts, index, host)
	} else if !on && found {
		hosts = slices.Delete(hosts, index, index+1)
	}
	if len(hosts) == 0 {
		delete(settings, "insecure-registries")
	} else {
		settings["insecure-registries"] = hosts
	}

	var output bytes.Buffer
	encoder := json.NewEncoder(&output)
	encoder.SetIndent("", "  ")
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(settings); err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}

// insecureOf returns the insecure registries in sorted order.
func insecureOf(doc []byte) ([]string, error) {
	if len(bytes.TrimSpace(doc)) == 0 {
		return nil, nil
	}
	if !utf8.Valid(doc) {
		return nil, errors.New("daemon.json must be valid UTF-8")
	}

	var settings map[string]json.RawMessage
	if err := json.Unmarshal(doc, &settings); err != nil {
		return nil, err
	}
	if settings == nil {
		return nil, errors.New("daemon.json must contain a JSON object")
	}
	raw, ok := settings["insecure-registries"]
	if !ok {
		return nil, nil
	}

	var entries []*string
	if err := json.Unmarshal(raw, &entries); err != nil || entries == nil {
		return nil, errors.New("insecure-registries must be an array of strings")
	}
	hosts := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry == nil {
			return nil, errors.New("insecure-registries must be an array of strings")
		}
		hosts = append(hosts, *entry)
	}
	slices.Sort(hosts)
	return hosts, nil
}
