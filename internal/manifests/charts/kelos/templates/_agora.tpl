{{- define "kelos.agoraURL" -}}
{{- if (.root.Values.agora.bundled | default dict).enabled -}}
{{- if .url -}}
{{- fail (printf "%s must be empty for bundled Agora" .field) -}}
{{- end -}}
https://kelos-agora.{{ .root.Release.Namespace }}.svc
{{- else -}}
{{- if not (regexMatch "^https://[^/?#@$[:space:]]+(/[^?#$[:space:]]*)?$" .url) -}}
{{- fail (printf "%s must be an HTTPS base URL" .field) -}}
{{- end -}}
{{- .url -}}
{{- end -}}
{{- end -}}
