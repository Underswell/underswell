//go:build darwin && !ios

package runner

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"os/exec"
	"strings"
	"syscall"
)

func init() {
	checkPlatformMount = checkDarwinMount
}

func checkDarwinMount(m Mount) error {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(m.Path, &stat); err != nil {
		return m.checkAPFS("", "", "", err)
	}
	fsType := statfsString(stat.Fstypename[:])
	mountpoint := statfsString(stat.Mntonname[:])
	out, err := exec.Command("/usr/sbin/diskutil", "info", "-plist", m.Path).Output()
	if err != nil {
		return m.checkAPFS(fsType, mountpoint, "", err)
	}
	uuid, err := readVolumeUUID(out)
	return m.checkAPFS(fsType, mountpoint, uuid, err)
}

func readVolumeUUID(out []byte) (string, error) {
	decoder := xml.NewDecoder(bytes.NewReader(out))
	var err error
	next := func(skipSpace bool) xml.Token {
		for err == nil {
			var token xml.Token
			token, err = decoder.Token()
			switch value := token.(type) {
			case xml.Comment, xml.Directive, xml.ProcInst:
				continue
			case xml.CharData:
				if skipSpace && len(bytes.TrimSpace(value)) == 0 {
					continue
				}
			}
			return token
		}
		return nil
	}
	open := func(name string) bool {
		start, ok := next(true).(xml.StartElement)
		return ok && start.Name == (xml.Name{Local: name})
	}
	readText := func() (string, bool) {
		var text strings.Builder
		for {
			switch token := next(false).(type) {
			case xml.CharData:
				text.Write(token)
			case xml.EndElement:
				return text.String(), true
			default:
				return "", false
			}
		}
	}

	invalid := errors.New("invalid or missing VolumeUUID in diskutil plist")
	var uuid string
	if open("plist") && open("dict") {
		for {
			token := next(true)
			if _, end := token.(xml.EndElement); end {
				_, closed := next(true).(xml.EndElement)
				if closed && next(true) == nil && err == io.EOF && uuid != "" {
					return uuid, nil
				}
				break
			}
			key, ok := token.(xml.StartElement)
			if !ok || key.Name != (xml.Name{Local: "key"}) {
				break
			}
			name, ok := readText()
			if !ok {
				break
			}
			value, ok := next(true).(xml.StartElement)
			if !ok || value.Name.Local == "key" {
				break
			}
			if name != "VolumeUUID" {
				for depth := 1; depth > 0 && err == nil; {
					switch token := next(false).(type) {
					case xml.StartElement:
						if token.Name != (xml.Name{Local: "key"}) {
							depth++
							continue
						}
						nestedKey, ok := readText()
						if err == nil && (!ok || nestedKey == "VolumeUUID") {
							err = invalid
						}
					case xml.EndElement:
						depth--
					}
				}
				continue
			}
			if uuid != "" || value.Name != (xml.Name{Local: "string"}) {
				break
			}
			uuid, ok = readText()
			if !ok || uuid == "" {
				break
			}
		}
	}
	if err == nil || err == io.EOF {
		err = invalid
	}
	return uuid, err
}

func statfsString(field []int8) string {
	var text strings.Builder
	for _, c := range field {
		if c == 0 {
			break
		}
		text.WriteByte(byte(c))
	}
	return text.String()
}
