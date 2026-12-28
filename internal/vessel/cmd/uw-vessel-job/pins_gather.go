package main

import (
	"errors"
	"fmt"
	"path/filepath"
)

// collectPins gathers the four groups and renders them.
func collectPins(h pinHost) (string, error) {
	if name := h.missingSource(); name != "" {
		return "", fmt.Errorf("%w: %s", errNoHostSource, name)
	}
	c := &pinCollector{h: h, vals: map[string]string{}}
	id := h.getenv("UW_EXECUTION_ID")
	if id == "" {
		c.put("execution_id", "", errors.New("UW_EXECUTION_ID is not set"))
	}
	c.vals["execution_id"] = id
	ws, err := h.workspace()
	c.put("workspace", ws, err)
	user, uid, err := h.account()
	c.put("user", user, err)
	c.put("uid", fmt.Sprint(uid), err)
	tc, tcErr := pinRoot(h, "toolchain")
	c.put("toolchain_path", tc, tcErr)
	sdk, sdkErr := pinRoot(h, "sdk")
	c.put("sdk_name", filepath.Base(sdk), sdkErr)
	if tcErr == nil && sdkErr == nil {
		pinMeasured(c, tc, sdk)
	}
	for key, state := range runProbes(h.getenv, h.ops) {
		c.vals[key] = state
	}
	return c.result()
}
