// Jenkinsfile for openproject-mcp-operator
//
// Mirrors the pattern used in the main openproject-mcp repo:
// checkout -> lint+test -> semver -> buildx multi-arch -> trivy -> helm lint -> push.
// Deploy stage is intentionally absent here - the operator chart is consumed
// by the platform repo's manifests so deploys happen there, not in this pipeline.

pipeline {
  agent any

  options {
    timestamps()
    ansiColor('xterm')
    buildDiscarder(logRotator(numToKeepStr: '20'))
    timeout(time: 30, unit: 'MINUTES')
  }

  environment {
    REPO     = 'csye7125-CloudJourney/openproject-mcp-operator'
    DOCKERHUB = credentials('dockerhub-token')
  }

  stages {
    stage('Checkout') {
      steps {
        checkout scm
        script {
          env.GIT_SHORT_SHA = sh(returnStdout: true, script: 'git rev-parse --short HEAD').trim()
          env.VERSION = readFile('VERSION').trim()
        }
        echo "Building ${REPO}:${VERSION} sha=${GIT_SHORT_SHA}"
      }
    }

    stage('Lint') {
      steps {
        sh 'go vet ./...'
        sh 'test -z "$(gofmt -l . | tee /dev/stderr)"'
      }
    }

    stage('Test') {
      steps {
        sh 'go test -race -coverprofile=cover.out ./...'
      }
      post {
        always {
          archiveArtifacts artifacts: 'cover.out', allowEmptyArchive: true
        }
      }
    }

    stage('Generate + manifests drift check') {
      steps {
        // Re-run codegen and fail the build if anything drifted from committed state.
        sh 'make generate manifests'
        sh 'git diff --exit-code || (echo "Generated code/manifests drift detected" && exit 1)'
      }
    }

    stage('Helm lint') {
      steps {
        sh 'helm lint helm/openproject-mcp-operator/'
        sh 'helm template smoke helm/openproject-mcp-operator/ > /tmp/operator-render.yaml'
      }
    }

    stage('Setup buildx') {
      steps {
        sh '''
          docker buildx inspect operator-builder >/dev/null 2>&1 || \
            docker buildx create --name operator-builder --use
          docker buildx use operator-builder
          docker run --privileged --rm tonistiigi/binfmt --install all || true
        '''
      }
    }

    stage('Buildx push') {
      steps {
        sh '''
          echo "$DOCKERHUB_PSW" | docker login -u "$DOCKERHUB_USR" --password-stdin
          docker buildx build \
            --platform linux/amd64,linux/arm64 \
            --build-arg VERSION=${VERSION} \
            --build-arg REVISION=${GIT_SHORT_SHA} \
            --label org.opencontainers.image.version=${VERSION} \
            --label org.opencontainers.image.revision=${GIT_SHORT_SHA} \
            --label org.opencontainers.image.source=https://github.com/csye7125-CloudJourney/openproject-mcp-operator \
            -t ${REPO}:${VERSION} \
            -t ${REPO}:latest \
            --push .
        '''
      }
    }

    stage('Trivy scan') {
      steps {
        sh 'trivy image --severity HIGH,CRITICAL --exit-code 1 ${REPO}:${VERSION}'
      }
    }

    stage('Package chart') {
      steps {
        sh 'helm package helm/openproject-mcp-operator/ -d /tmp/'
        archiveArtifacts artifacts: '/tmp/openproject-mcp-operator-*.tgz', allowEmptyArchive: true
      }
    }
  }

  post {
    always {
      sh 'docker buildx rm operator-builder || true'
    }
    failure {
      // No Slack - emit a K8s event via the platform's notifier sidecar.
      sh '''
        kubectl create event operator-build-failed \
          --reason=CIFailure \
          --message="openproject-mcp-operator build ${VERSION} failed" || true
      '''
    }
  }
}
