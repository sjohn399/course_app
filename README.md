# Environments

## Overview

- **Production app**: `theoryunderground`
- **Production URL**: https://theoryunderground.fly.dev
- **Volume name**: `theoryunderground_data`
- **Deployment trigger for production**: Push to `production` branch
---
- **Staging app**: `theoryunderground-staging`
- **Staging URL**: https://theoryunderground-staging.fly.dev
- **Volume name**: `theoryunderground_staging_data`
- **Deployment trigger for staging**: Push to `main` branch

### Local Development

Tailwind CLI command: npx @tailwindcss/cli -i ./assets/css/input.css -o ./assets/css/output.css --watch
### Manual Deployment

#### For production
```bash
fly deploy --config fly.toml
```

#### For staging
```bash
fly deploy --config fly.staging.toml
```
## Deployment Workflows

### Staging Deployment
- **Branch**: `main`
- **Workflow**: `.github/workflows/fly-deploy.yml`
- **Config**: `fly.staging.toml`
- **App**: `theoryunderground-staging`

### Production Deployment
- **Branch**: `production`
- **Workflow**: `.github/workflows/fly-deploy-production.yml`
- **Config**: `fly.toml`
- **App**: `tu-pwa-poc`

## Secrets Required
- Ensure `FLY_API_TOKEN` is set in GitHub repository secrets.
- Ensure `SMTP_HOST` is set in Fly secrets.
- Ensure `SMTP_PORT` is set in Fly secrets.
- Ensure `SMTP_USERNAME` is set in Fly secrets.
- Ensure `SMTP_PASSWORD` is set in Fly secrets.

## Volume Management

### Check volume status
```bash
fly volumes list --app theoryunderground
```

### Create volume snapshot (backup)
```bash
fly volumes snapshots create theoryunderground_data --app theoryunderground
```

### List snapshots
```bash
fly volumes snapshots list theoryunderground_data --app theoryunderground
```
