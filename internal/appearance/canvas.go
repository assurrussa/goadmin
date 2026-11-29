package appearance

import (
	"bytes"
	"encoding/json"
	"strings"
)

// ThemePair keeps the cache immutable and makes both color schemes explicit.
type ThemePair[T any] struct {
	Light T `json:"light"`
	Dark  T `json:"dark"`
}

type Canvas struct {
	Mode     string `json:"mode"`
	Color    string `json:"color"`
	ColorEnd string `json:"colorEnd"`
}

const inheritCanvas = "inherit"

func canvasDefaults(pair ThemePair[Canvas]) ThemePair[Canvas] {
	if pair.Light.Mode == "" {
		pair.Light.Mode = inheritCanvas
	}
	if pair.Dark.Mode == "" {
		pair.Dark.Mode = inheritCanvas
	}
	return pair
}

func decodePair[T any](raw json.RawMessage, decode func(json.RawMessage) (T, error)) (ThemePair[T], error) {
	var values ThemePair[json.RawMessage]
	var pair ThemePair[T]
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&values); err != nil {
		return pair, ErrInvalid
	}
	light, err := decode(values.Light)
	if err != nil {
		return pair, err
	}
	dark, err := decode(values.Dark)
	if err != nil {
		return pair, err
	}
	return ThemePair[T]{Light: light, Dark: dark}, nil
}

func decodeLink(raw json.RawMessage) (string, error) {
	var value *string
	if err := json.Unmarshal(raw, &value); err != nil || value == nil || (*value != "" && !accentPattern.MatchString(*value)) {
		return "", ErrInvalid
	}
	return strings.ToUpper(*value), nil
}

func decodeCanvas(raw json.RawMessage) (Canvas, error) {
	var values struct {
		Mode     string          `json:"mode"`
		Color    json.RawMessage `json:"color"`
		ColorEnd json.RawMessage `json:"colorEnd"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&values); err != nil {
		return Canvas{}, ErrInvalid
	}
	color, err := decodeLink(values.Color)
	if err != nil {
		return Canvas{}, err
	}
	end, err := decodeLink(values.ColorEnd)
	if err != nil {
		return Canvas{}, err
	}
	switch values.Mode {
	case inheritCanvas:
		if color != "" || end != "" {
			return Canvas{}, ErrInvalid
		}
	case "solid":
		if color == "" || end != "" {
			return Canvas{}, ErrInvalid
		}
	case "gradient":
		if color == "" || end == "" {
			return Canvas{}, ErrInvalid
		}
	default:
		return Canvas{}, ErrInvalid
	}
	return Canvas{Mode: values.Mode, Color: color, ColorEnd: end}, nil
}
