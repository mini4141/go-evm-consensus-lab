FROM prom/prometheus:v3.8.0
COPY prometheus-local.yml prometheus-cloud.yml /etc/prometheus/
ENV PROM_CONFIG=local
ENTRYPOINT ["/bin/sh", "-c", "exec /bin/prometheus --config.file=/etc/prometheus/prometheus-${PROM_CONFIG}.yml --storage.tsdb.path=/prometheus --storage.tsdb.retention.time=1d --web.listen-address=:9090"]
