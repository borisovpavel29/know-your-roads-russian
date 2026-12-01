package main

import (
	"bytes"
	"compress/zlib"
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

//go:embed card-stock.bin
var cardStock []byte

//go:embed card-ru.bin
var cardRussian []byte

var labels = map[string]string{
	"OFF": "ВЫКЛ.", "DIFFICULTY": "СЛОЖНОСТЬ", "REGIONS": "ВЛАДЕНИЯ",
	"CIVIL WAR": "ГРАЖДАНСКАЯ ВОЙНА", "DISCOVERY": "ИССЛЕДОВАНИЕ",
	"Bounty  ": "Штраф: ", " gold": " зол.", "No bounty": "Нет штрафа",
	"Unclaimed": "Без контроля", "Imperial Legion": "Имперский легион",
	"Stormcloaks": "Братья Бури", " of ": " из ", " places discovered": " мест открыто",
	"not yet visited": "не посещено", "Cleared": "Зачищено", "Not cleared": "Не зачищено",
	"REFILLS ABOUT ":        "ОБНОВИТСЯ ПРИМЕРНО ЧЕРЕЗ ",
	" DAYS AFTER CLEARING":  " ДН. ПОСЛЕ ЗАЧИСТКИ",
	" DAYS AFTER YOU LEAVE": " ДН. ПОСЛЕ УХОДА",
	"Drag the minimap to move it.  Drag the small handle or use the mouse wheel to resize.": "Перетащите миникарту для перемещения. Потяните за маркер или прокрутите колёсико для изменения размера.",
	"COMPASS": "КОМПАС", "YOUR SCREEN": "ВАШ ЭКРАН", "THIS BOX IS YOUR SCREEN": "ЭТА РАМКА ИЗОБРАЖАЕТ ЭКРАН",
	"No mouse?  Use the Position and Size sliders on the Minimap page instead.": "Без мыши используйте ползунки положения и размера на странице «Миникарта».",
	"The map inside the disc is a live preview of where you are standing.":      "В круге показана миникарта вашей текущей местности.",
	"%     SIZE ":            "%     РАЗМЕР ",
	"THE WAYFARER'S VANTAGE": "ВЗГЛЯД СТРАННИКА", "MINIMAP AND MAP OVERLAY": "МИНИКАРТА И СЛОИ КАРТЫ",
}

func translatePush(data []byte) ([]byte, error) {
	out := make([]byte, 0, len(data))
	for len(data) != 0 {
		kind := data[0]
		out = append(out, kind)
		data = data[1:]
		if kind == 0 {
			end := bytes.IndexByte(data, 0)
			if end < 0 {
				return nil, errors.New("unterminated ActionPush string")
			}
			value := string(data[:end])
			if translated, ok := labels[value]; ok {
				value = translated
			}
			out = append(out, value...)
			out = append(out, 0)
			data = data[end+1:]
			continue
		}
		sizes := [...]int{0, 4, 0, 0, 1, 1, 8, 4, 1, 2}
		if int(kind) >= len(sizes) || sizes[kind] > len(data) {
			return nil, errors.New("invalid ActionPush value")
		}
		size := sizes[kind]
		out = append(out, data[:size]...)
		data = data[size:]
	}
	return out, nil
}

func translateActions(data []byte) ([]byte, error) {
	type branch struct{ offset, target int }
	var branches []branch
	offsets := make(map[int]int)
	out := make([]byte, 0, len(data))
	for start := 0; start < len(data); {
		offsets[start] = len(out)
		code := data[start]
		start++
		out = append(out, code)
		if code < 0x80 {
			continue
		}
		if len(data)-start < 2 {
			return nil, io.ErrUnexpectedEOF
		}
		size := int(binary.LittleEndian.Uint16(data[start:]))
		start += 2
		if size > len(data)-start {
			return nil, io.ErrUnexpectedEOF
		}
		payload := data[start : start+size]
		start += size
		var body []byte
		switch code {
		case 0x96:
			var err error
			payload, err = translatePush(payload)
			if err != nil {
				return nil, err
			}
		case 0x9b, 0x8e:
			if size < 2 {
				return nil, errors.New("invalid function header")
			}
			bodySize := int(binary.LittleEndian.Uint16(payload[size-2:]))
			if bodySize > len(data)-start {
				return nil, io.ErrUnexpectedEOF
			}
			var err error
			body, err = translateActions(data[start : start+bodySize])
			if err != nil {
				return nil, err
			}
			if len(body) > 65535 {
				return nil, errors.New("function exceeds AVM1 size limit")
			}
			start += bodySize
			payload = bytes.Clone(payload)
			binary.LittleEndian.PutUint16(payload[size-2:], uint16(len(body)))
		case 0x99, 0x9d:
			if size != 2 {
				return nil, errors.New("invalid branch")
			}
			target := start + int(int16(binary.LittleEndian.Uint16(payload)))
			branches = append(branches, branch{len(out) + 2, target})
		}
		if len(payload) > 65535 {
			return nil, errors.New("action exceeds AVM1 size limit")
		}
		out = binary.LittleEndian.AppendUint16(out, uint16(len(payload)))
		out = append(out, payload...)
		out = append(out, body...)
	}
	offsets[len(data)] = len(out)
	for _, b := range branches {
		target, ok := offsets[b.target]
		delta := target - (b.offset + 2)
		if !ok || delta < -32768 || delta > 32767 {
			return nil, fmt.Errorf("invalid branch target %d", b.target)
		}
		binary.LittleEndian.PutUint16(out[b.offset:], uint16(int16(delta)))
	}
	return out, nil
}

func translateSWF(data []byte) ([]byte, error) {
	if len(data) < 9 {
		return nil, io.ErrUnexpectedEOF
	}
	body := data[8:]
	switch string(data[:3]) {
	case "FWS":
	case "CWS":
		r, err := zlib.NewReader(bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		body, err = io.ReadAll(r)
		r.Close()
		if err != nil {
			return nil, err
		}
	default:
		return nil, errors.New("unsupported SWF signature")
	}
	if len(body) == 0 || uint64(len(body))+8 != uint64(binary.LittleEndian.Uint32(data[4:])) {
		return nil, errors.New("invalid SWF length")
	}
	header := (5+4*int(body[0]>>3)+7)/8 + 4
	if header > len(body) {
		return nil, io.ErrUnexpectedEOF
	}
	out := bytes.Clone(body[:header])
	changed := false
	for pos := header; pos < len(body); {
		start := pos
		if len(body)-pos < 2 {
			return nil, io.ErrUnexpectedEOF
		}
		tag := binary.LittleEndian.Uint16(body[pos:])
		pos += 2
		size := int(tag & 63)
		if size == 63 {
			if len(body)-pos < 4 {
				return nil, io.ErrUnexpectedEOF
			}
			size = int(binary.LittleEndian.Uint32(body[pos:]))
			pos += 4
		}
		if size > len(body)-pos {
			return nil, io.ErrUnexpectedEOF
		}
		payload := body[pos : pos+size]
		pos += size
		if tag>>6 != 12 {
			out = append(out, body[start:pos]...)
			continue
		}
		if bytes.Contains(payload, cardStock) {
			payload = bytes.Replace(payload, cardStock, cardRussian, 1)
			changed = true
		}
		translated, err := translateActions(payload)
		if err != nil {
			return nil, err
		}
		if bytes.Equal(body[pos-size:pos], translated) {
			out = append(out, body[start:pos]...)
			continue
		}
		changed = true
		out = binary.LittleEndian.AppendUint16(out, tag&^63|63)
		out = binary.LittleEndian.AppendUint32(out, uint32(len(translated)))
		out = append(out, translated...)
	}
	if !changed {
		return data, nil
	}
	result := bytes.Clone(data[:8])
	binary.LittleEndian.PutUint32(result[4:], uint32(len(out)+8))
	if string(data[:3]) == "CWS" {
		buffer := bytes.NewBuffer(result)
		w := zlib.NewWriter(buffer)
		if _, err := w.Write(out); err != nil {
			return nil, err
		}
		if err := w.Close(); err != nil {
			return nil, err
		}
		return buffer.Bytes(), nil
	}
	return append(result, out...), nil
}

func patchFile(path string) error {
	original, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	data, err := translateSWF(original)
	if err != nil || bytes.Equal(original, data) {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), "kyr-ru-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	_, writeErr := temp.Write(data)
	if closeErr := temp.Close(); writeErr == nil {
		writeErr = closeErr
	}
	if writeErr != nil {
		return writeErr
	}
	return os.Rename(temp.Name(), path)
}

func option(args []string, name, fallback string) string {
	for i, arg := range args {
		if arg == "-"+name && i+1 < len(args) {
			return args[i+1]
		}
		if value, ok := strings.CutPrefix(arg, "-"+name+"="); ok {
			return value
		}
	}
	return fallback
}

func run(args []string) error {
	if len(args) >= 2 && args[0] == "-localize-swf" {
		for _, path := range args[1:] {
			if err := patchFile(path); err != nil {
				return fmt.Errorf("%s: %w", path, err)
			}
		}
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	data := filepath.Join(option(args, "game", "."), "Data", "Interface")
	mapPath := option(args, "mapswf", filepath.Join(data, "InfinityUI", "Map", "KnowYourRoads.swf"))
	placePath := filepath.Join(option(args, "datadir", filepath.Join(data, "knowyourroads")), "place.swf")
	mode := option(args, "mode", "compass")
	stamp := mapPath + ".ru-language"
	language := option(args, "lang", "russian")
	if option(args, "lang", "") == "" {
		args = append(args, "-lang", language)
	}
	if mode == "map" {
		saved, _ := os.ReadFile(stamp)
		if string(saved) != language {
			args = append(args, "-force")
		}
	}
	cmd := exec.Command(filepath.Join(filepath.Dir(exe), "KnowYourRoadsGen.original.exe"), args...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	if err := cmd.Run(); err != nil || mode != "map" {
		return err
	}
	// The generator can return success without writing data. Its state file
	// is created only after successful generation.
	if _, err := os.Stat(mapPath + ".state"); err != nil {
		return err
	}
	for _, path := range []string{mapPath, placePath} {
		if err := patchFile(path); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
	}
	return os.WriteFile(stamp, []byte(language), 0644)
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		if path := option(os.Args[1:], "log", ""); path != "" {
			if log, openErr := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644); openErr == nil {
				fmt.Fprintln(log, "Russian localization:", err)
				log.Close()
			}
		}
		os.Exit(1)
	}
}
