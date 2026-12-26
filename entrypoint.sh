#!/bin/bash
# Start the web UI, then hand PID 1 to CrowdSec's own start script.
workbench &
exec /bin/bash /docker_start.sh
