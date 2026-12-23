// CI/CD for the gceme sample app (Jenkins + Docker Desktop Kubernetes).
//
// Everything this pipeline uses lives in the ci/ folder of this repo. The original
// files (sample-app/, jenkins/, docs/, tests/) are left untouched and are ignored.
// The Jenkins job reads this file through scriptPath 'ci/Jenkinsfile' (jenkins/casc.yaml).
//
// The stages are defined once in the shared library "gceme-cicd" (the cicd repo,
// registered in Jenkins by JCasC); this file only configures them for this repo.
// What the pipeline does: see the cicd repo's docs/PIPELINE.md.
@Library('gceme-cicd') _

gcemePipeline(
  appName:         'gceme',
  appDir:          'sample-app',   // go.mod, Dockerfile, .golangci.yml and k8s/ live here
  devNamespace:    'gceme-dev',
  prodNamespace:   'gceme-prod',
  releaseBranches: ['main', 'master'], // only the default branch can be deployed to production
  coverageMin:     '60'
)
