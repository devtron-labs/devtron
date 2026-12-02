## Enhancements
## Bugs
- fix: GetClientIP discards real IP on multi-hop X-Forwarded-For and leaves a port on the RemoteAddr fallback (#7101)
- fix: system executor fails trigger on cm/secret create errors and reads active job conditions (#7100)
- fix: resolve {sha} in custom image tag to the tag commit for webhook tag builds (#7092) (#7099)
- fix: skip NoRows error logs for Argo CD status updates of unmanaged apps (#7095) (#7098)
- fix: route non-TLS GitOps credential template through ArgoCD repo-creds API instead of deprecated argocd-cm (ArgoCD v3 compat) (#7070)
- fix: load logs page for failed CI builds from slack notification (#7094)
- fix: attribute key validation in attributes api - oss (#7093)
- fix: container repo deletion protection for scoped variables (#7078)
## Others
- chore: upgrade NATS server to 2.14.9 and nats.go to v1.53.1 - oss (#7079)
