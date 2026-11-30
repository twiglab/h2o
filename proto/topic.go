package proto

import (
	"fmt"
	"strings"
)

const H2O = "h2o"

const (
	DATA = "data"
	OPT  = "opt"

	ONOFF = "onoff"
	QUOTA = "quota"
)

const (
	ON  = "ON"
	OFF = "OFF"
)

const (
	TYPE_ELECTRICITY = "E"
	TYPE_WATER       = "W"
	TYPE_GAS         = "G"
	TYPE_TIME_TICK   = "TIME_TICK"
)

const (
	TOPIC_LEN_DATA  = 5
	TOPIC_LEN_ONOFF = 5
)

func TopicPart(topic string, size int) ([]string, error) {
	parts := strings.Split(topic, "/")
	if len(parts) != size || parts[0] != H2O {
		return nil, fmt.Errorf("invalid h2o topic: %q", topic)
	}

	for _, n := range parts {
		if n == "" {
			return parts, fmt.Errorf("topic part %s is empty", n)
		}
	}

	return parts, nil
}

func MakeTopic(typ string, parts ...string) string {
	c := append([]string{H2O, typ}, parts...)
	return strings.Join(c, "/")
}
