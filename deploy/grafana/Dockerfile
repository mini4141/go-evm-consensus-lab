FROM grafana/grafana:12.3.0
ENV GF_AUTH_ANONYMOUS_ENABLED=true GF_AUTH_ANONYMOUS_ORG_ROLE=Viewer GF_AUTH_DISABLE_LOGIN_FORM=true \
    GF_USERS_DEFAULT_THEME=dark GF_ANALYTICS_REPORTING_ENABLED=false GF_ANALYTICS_CHECK_FOR_UPDATES=false \
    GF_NEWS_NEWS_FEED_ENABLED=false PROMETHEUS_URL=http://prometheus:9090 \
    GF_DASHBOARDS_DEFAULT_HOME_DASHBOARD_PATH=/var/lib/grafana/dashboards/chain.json
COPY provisioning /etc/grafana/provisioning
COPY dashboards /var/lib/grafana/dashboards
