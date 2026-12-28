#!/bin/sh
# Regenerates internal/pb from the .proto files in this folder.
# Needs protoc-gen-go on PATH and uv (for a self-contained protoc).
set -e
cd "$(dirname "$0")"
M=github.com/azvyae/goshare/internal/pb
uvx --from grpcio-tools python -m grpc_tools.protoc -I. \
  --go_out=.. --go_opt=module=github.com/azvyae/goshare \
  --go_opt=Moffline_wire_formats.proto=$M/connections \
  --go_opt=Mwire_format.proto=$M/sharing \
  --go_opt=Mukey.proto=$M/securegcm \
  --go_opt=Mdevice_to_device.proto=$M/securegcm \
  --go_opt=Msecuremessage.proto=$M/securemessage \
  offline_wire_formats.proto wire_format.proto ukey.proto device_to_device.proto securemessage.proto
