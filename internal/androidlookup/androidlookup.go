package androidlookup

import (
	"context"
	"time"

	"github.com/egoist/mygo"
)

func Speak(text string, us bool) bool {
	if text == "" {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	err := mygo.Native("androidlookup").Call(ctx, "speak", map[string]any{
		"text": text,
		"us":   us,
	}, nil)
	return err == nil
}

func StopSpeak() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = mygo.Native("androidlookup").Call(ctx, "stop", nil, nil)
}
