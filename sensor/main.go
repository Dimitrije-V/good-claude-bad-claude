// sensor reads the Apple Silicon accelerometer and emits tap/smack
// events as newline-delimited JSON on stdout.
//
// Must run as root (setuid) because the accelerometer lives in a
// privileged shared-memory region.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/taigrr/apple-silicon-accelerometer/detector"
	"github.com/taigrr/apple-silicon-accelerometer/sensor"
	"github.com/taigrr/apple-silicon-accelerometer/shm"
)

func main() {
	if os.Geteuid() != 0 {
		fmt.Fprintln(os.Stderr, "pet-sensor: requires root")
		os.Exit(1)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	accelRing, err := shm.CreateRing(shm.NameAccel)
	if err != nil {
		fmt.Fprintf(os.Stderr, "shm: %v\n", err)
		os.Exit(1)
	}
	defer accelRing.Close()
	defer accelRing.Unlink()

	sensorReady := make(chan struct{})
	sensorErr := make(chan error, 1)

	go func() {
		close(sensorReady)
		if err := sensor.Run(sensor.Config{AccelRing: accelRing, Restarts: 0}); err != nil {
			sensorErr <- err
		}
	}()

	select {
	case <-sensorReady:
	case err := <-sensorErr:
		fmt.Fprintf(os.Stderr, "sensor: %v\n", err)
		os.Exit(1)
	case <-ctx.Done():
		return
	}
	time.Sleep(100 * time.Millisecond)

	enc := json.NewEncoder(os.Stdout)
	enc.Encode(map[string]string{"type": "ready"})

	det := detector.New()
	var lastAccelTotal uint64
	var lastEventTime time.Time

	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-sensorErr:
			return
		case <-ticker.C:
		}

		now := time.Now()
		tNow := float64(now.UnixNano()) / 1e9

		samples, newTotal := accelRing.ReadNew(lastAccelTotal, shm.AccelScale)
		lastAccelTotal = newTotal
		if len(samples) > 200 {
			samples = samples[len(samples)-200:]
		}

		nSamples := len(samples)
		for idx, sample := range samples {
			tSample := tNow - float64(nSamples-idx-1)/float64(det.FS)
			det.Process(sample.X, sample.Y, sample.Z, tSample)
		}

		if len(det.Events) == 0 {
			continue
		}

		ev := det.Events[len(det.Events)-1]
		if ev.Time.Equal(lastEventTime) {
			continue
		}
		lastEventTime = ev.Time

		enc.Encode(map[string]interface{}{
			"type":      "event",
			"amplitude": ev.Amplitude,
			"severity":  ev.Severity,
		})
	}
}
