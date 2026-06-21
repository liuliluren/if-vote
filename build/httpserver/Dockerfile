# Runtime stage
FROM alpine:3.19

RUN apk add --no-cache ca-certificates tzdata wget

WORKDIR /app

# Copy web files first (changes more frequently, so put it before binary
# to ensure Docker detects changes to web/ independently)
COPY web ./web

# Copy pre-built binary from release/
COPY release/httpserver .

# Expose ports
EXPOSE 8080 9090

# Health check
HEALTHCHECK --interval=10s --timeout=3s --start-period=5s --retries=3 \
    CMD wget --no-verbose --tries=1 --spider http://localhost:8080/api/health || exit 1

# Run
CMD ["./httpserver"]

