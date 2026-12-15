// A simulated ROS 2 robot behind the rosbridge protocol, as its own process, for driving the rosbridge adapter without ROS 2 at hand.
package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/wangzhezhidao/robot-agent/internal/domain/tourian/emmi/rosbridge/rosbridgetest"
)

func main() {
	addr := flag.String("addr", ":9090", "address the rosbridge listens on")
	camera := flag.Bool("camera", true, "publish JPEG frames from the first camera")
	flag.Parse()
	robot := rosbridgetest.New()
	if *camera {
		robot = rosbridgetest.NewWithCamera()
	}
	defer robot.Close()

	log.Printf("rossim: rosbridge listening on %s", *addr)
	server := &http.Server{Addr: *addr, Handler: robot, ReadHeaderTimeout: 5 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Printf("rossim: %v", err)
	}
}
