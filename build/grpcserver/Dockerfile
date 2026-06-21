# Runtime stage
FROM alpine:3.19

RUN apk add --no-cache ca-certificates tzdata

WORKDIR /app

# Copy pre-built binary from release/
COPY release/grpcserver .

# Expose ports
EXPOSE 50051 9090

# Health check
HEALTHCHECK --interval=10s --timeout=3s --start-period=5s --retries=3 \
    CMD nc -z localhost 50051 || exit 1

# Run
CMD ["./grpcserver"]
