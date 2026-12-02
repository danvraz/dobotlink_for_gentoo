package bridge

import (
	"bytes"
	"encoding/binary"
	"math"
	"strings"
)

type readCommand struct {
	id     byte
	decode func([]byte, string) any
}

var readCommands = map[string]readCommand{
	"GetDeviceSN":              {0, stringValue("deviceSN")},
	"GetDeviceName":            {1, stringValue("deviceName")},
	"GetDeviceVersion":         {2, deviceVersion},
	"GetDeviceWithL":           {3, readRailEnabled},
	"GetProductName":           {7, stringValue("productName")},
	"GetPose":                  {10, readPose},
	"GetPoseL":                 {13, floatFields("positionL")},
	"GetAlarmsState":           {20, readAlarms},
	"GetHOMEParams":            {30, floatFields("x", "y", "z", "r")},
	"GetJOGJointParams":        {70, motionParameters},
	"GetJOGCoordinateParams":   {71, motionParameters},
	"GetJOGCommonParams":       {72, floatFields("velocityRatio", "accelerationRatio")},
	"GetPTPJointParams":        {80, motionParameters},
	"GetPTPCommonParams":       {83, floatFields("velocityRatio", "accelerationRatio")},
	"GetQueuedCmdCurrentIndex": {246, readQueueIndex},
	"GetQueuedCmdLeftSpace":    {247, readQueueSpace},
}

func parameterString(params []byte) string {
	value, _, _ := bytes.Cut(params, []byte{0})
	return strings.ToValidUTF8(string(value), "\ufffd")
}

func stringValue(key string) func([]byte, string) any {
	return func(params []byte, _ string) any {
		if len(params) == 0 {
			return nil
		}
		return map[string]string{key: parameterString(params)}
	}
}

func deviceVersion(params []byte, model string) any {
	if len(params) < 3 {
		return nil
	}
	result := map[string]byte{"majorVersion": params[0], "minorVersion": params[1], "revision": params[2]}
	offset := 3
	if model == "Magician" {
		offset = 13
	}
	if len(params) > offset {
		result["hwVersion"] = params[offset]
	}
	return result
}

func readRailEnabled(params []byte, _ string) any {
	if len(params) != 1 {
		return nil
	}
	return map[string]bool{"isEnabled": params[0] != 0}
}

func floats(params []byte, count int) []float64 {
	if len(params) != count*4 {
		return nil
	}
	values := make([]float64, count)
	for i := range values {
		v := float64(math.Float32frombits(binary.LittleEndian.Uint32(params[i*4:])))
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil
		}
		values[i] = v
	}
	return values
}

type Pose struct {
	X          float64   `json:"x"`
	Y          float64   `json:"y"`
	Z          float64   `json:"z"`
	R          float64   `json:"r"`
	JointAngle []float64 `json:"jointAngle"`
}

func readPose(params []byte, _ string) any {
	v := floats(params, 8)
	if v == nil {
		return nil
	}
	return Pose{v[0], v[1], v[2], v[3], v[4:]}
}

func floatFields(keys ...string) func([]byte, string) any {
	return func(params []byte, _ string) any {
		v := floats(params, len(keys))
		if v == nil {
			return nil
		}
		result := make(map[string]float64, len(keys))
		for i, key := range keys {
			result[key] = v[i]
		}
		return result
	}
}

func motionParameters(params []byte, _ string) any {
	v := floats(params, 8)
	if v == nil {
		return nil
	}
	return map[string][]float64{"velocity": v[:4], "acceleration": v[4:]}
}

func readAlarms(params []byte, _ string) any {
	if len(params) != 16 {
		return nil
	}
	state := make([]int, len(params))
	for i, value := range params {
		state[i] = int(value)
	}
	return map[string][]int{"state": state}
}

func readQueueIndex(params []byte, _ string) any {
	if len(params) != 8 {
		return nil
	}
	return map[string]uint64{"queuedCmdIndex": binary.LittleEndian.Uint64(params)}
}

func readQueueSpace(params []byte, _ string) any {
	switch len(params) {
	case 4:
		return map[string]uint32{"leftSpace": binary.LittleEndian.Uint32(params)}
	case 8:
		return map[string]uint64{"leftSpace": binary.LittleEndian.Uint64(params)}
	default:
		return nil
	}
}
