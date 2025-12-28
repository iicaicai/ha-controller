# GEMINI.md - ha-controller

## Project Overview

This project is a high-availability (HA) controller written in Go. It's designed to monitor a primary service's heartbeat in `etcd` and automatically trigger a failover to a secondary service if the primary becomes unavailable. The failover mechanism involves updating an Nginx upstream configuration file to redirect traffic to the secondary server and then reloading Nginx.

The controller performs the following actions:
1.  Connects to an `etcd` cluster.
2.  Initializes Nginx to point to the primary service.
3.  Watches a specific `etcd` key for heartbeat signals from the primary service.
4.  If the heartbeat key is deleted (indicating a primary failure), it checks the health of the secondary service.
5.  If the secondary is healthy, it updates the Nginx configuration to point to the secondary and reloads Nginx.
6.  Sends an email alert upon failover.

## Building and Running

### Prerequisites

*   Go 1.25.5 or later
*   An `etcd` cluster accessible to the controller
*   Nginx installed on the same machine as the controller

### Configuration

The controller's configuration is hardcoded in the `main.go` file. For a production environment, you should modify this to use environment variables or a configuration file.

Key configuration options:
*   `EtcdEndpoints`: A list of `etcd` server addresses.
*   `PrimaryIP`: The IP address of the primary service.
*   `SecondaryIP`: The IP address of the secondary service.
*   `NginxConfPath`: The path to the Nginx upstream configuration file to be managed by the controller.
*   `UserEmail`: The email address for sending alerts.

### Building

To build the controller, run the following command:

```sh
go build
```

This will create an executable file named `ha-controller` in the current directory.

### Running

To run the controller:

```sh
./ha-controller
```

The controller will start, connect to `etcd`, and begin monitoring the primary service.

## Development Conventions

### Code Style

The code follows standard Go formatting and conventions. Use `gofmt` to format your code before committing.

### Dependencies

Dependencies are managed using Go modules. The `go.mod` file lists the direct and indirect dependencies. To add a new dependency, use `go get`.

### Heartbeat Mechanism

The primary service is expected to maintain a lease on the `etcd` key `/services/backend/primary/heartbeat`. If the service fails, the lease will expire, and `etcd` will automatically delete the key. The controller watches for this deletion event.

The secondary service is expected to report its health status to the `/services/backend/secondary/status` key in `etcd` with the value "healthy".
