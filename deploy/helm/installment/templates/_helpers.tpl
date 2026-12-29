{{/*
A named template: a piece of YAML that we write once and use in 3 places
(API, migration job, cron job). They all need the same database settings.
*/}}
{{- define "installment.dbenv" -}}
- name: POSTGRES_PASSWORD
  valueFrom:
    secretKeyRef:
      name: {{ .Values.postgres.secretName }}
      key: {{ .Values.postgres.secretKey }}
- name: DATABASE_URL
  value: postgres://{{ .Values.postgres.user }}:$(POSTGRES_PASSWORD)@{{ .Values.postgres.host }}:5432/{{ .Values.postgres.database }}?sslmode=disable
{{- end }}

{{- define "installment.image" -}}
{{ .Values.image.repository }}:{{ .Values.image.tag }}
{{- end }}
