# Установка Gachinetes

[Что такое Gachinetes](README.ru.md)

## Что вы получите

| Приложение | Что оно даёт | Cozystack | Любой Kubernetes | Свой компьютер |
|---|---|---|---|---|
| Gachinetes | Отдельный кластер Kubernetes на виртуальных машинах, хранилище которого ведёт запись на кассету: перемотка, восстановление удалённого, фантазии и страница VHS | да | если в кластере есть [KubeVirt](https://kubevirt.io), потому что приложение создаёт виртуальные машины | нет: нужен KubeVirt |
| Gachinetes Gym | Рефери, скедулер и политики допуска в уже существующем кластере | да, в кластере, который создало приложение Kubernetes из Cozystack | да, чартом `gachinetes-gym-cluster` | в kind |
| Gachinetes Handbook | Эта документация в виде сайта | да | да | в kind |
| Gachinetes Lab | Упражнения в браузере, в которых работает код самого проекта | да | да | в kind |
| Gachinetes Workbench | Кластер, справочник и упражнения одним заказом | да | нет: ему нужны Flux и каталог Cozystack; установите части по отдельности | нет |

Что будет работать в кластере, зависит от его хранилища:

| Часть | Кластер, который у вас уже есть | Кластер, созданный Gachinetes | Почему |
|---|---|---|---|
| Бои, пояса, бюджеты, контракты | да | да | Рефери — обычный клиент API и admission webhook |
| Tag team, весовые категории, boys next door | начиная с Kubernetes 1.34 | да | Это второй скедулер для подов, которые его запросили |
| Leather | да | да | Это ValidatingAdmissionPolicy |
| Перемотка, история, кладбище, восстановление удалённого | нет | да | При сжатии etcd забывает старые версии объектов. Кассету ведёт хранилище kuberoot-store, а сменить своё хранилище изнутри кластер не может |
| Фантазии | нет | да | Фантазия начинается с копии кластера, а копия снимается с кассеты |
| Страница VHS | нет | да | Она показывает кассету |

## В Cozystack

### Что понадобится

- Cozystack 1.7.1 или новее. Это первый релиз, в котором `cozypkg` проверяет подпись репозитория.
- Чтобы подключить репозиторий, нужны права администратора кластера Cozystack и программа `flux`, которую вызывает `cozypkg`. Как её установить, рассказывает [документация Flux](https://fluxcd.io/flux/installation/#install-the-flux-cli). Чтобы заказать приложение, нужен kubeconfig тенанта или роль `super-admin` в нём. Роли `admin` доступны только приложения из состава Cozystack.
- Для кластера Gachinetes с размерами по умолчанию в квоте тенанта нужны 4 CPU и 8 ГиБ памяти, ещё немного для самого KubeVirt и по 20 ГиБ на диске хоста для каждой из двух нод. В самом маленьком кластере, который допускает чарт, у ноды control plane 2 виртуальных процессора и 2 ГиБ памяти, у рабочей ноды — 1 процессор и 1,5 ГиБ.
- Виртуальным машинам нужен доступ в интернет: при первом запуске они скачивают Kubernetes и Gachinetes.
- Для Gym нужен кластер, созданный приложением Kubernetes из Cozystack в том же тенанте.

### Где взять cozypkg

Linux, amd64 (для arm64 замените `amd64` во всех именах):

```bash
curl -fsSLO https://github.com/cozystack/cozystack/releases/download/v1.8.1/cozypkg-linux-amd64.tar.gz
curl -fsSLO https://github.com/cozystack/cozystack/releases/download/v1.8.1/cozypkg-checksums.txt
sha256sum --check --ignore-missing cozypkg-checksums.txt
tar -xzf cozypkg-linux-amd64.tar.gz cozypkg
sudo install cozypkg /usr/local/bin/
```

macOS с процессором Apple (для Intel замените `arm64` на `amd64`):

```bash
curl -fsSLO https://github.com/cozystack/cozystack/releases/download/v1.8.1/cozypkg-darwin-arm64.tar.gz
curl -fsSLO https://github.com/cozystack/cozystack/releases/download/v1.8.1/cozypkg-checksums.txt
shasum -a 256 --check --ignore-missing cozypkg-checksums.txt
tar -xzf cozypkg-darwin-arm64.tar.gz cozypkg
sudo install cozypkg /usr/local/bin/
```

### Администратору: подключить репозиторий

```bash
cozypkg tap oci://ghcr.io/tym83/gachinetes/catalog:v0.1.0
```

Эта команда подключает репозиторий, но ничего не устанавливает. Чтобы его приложения появились в каталоге, создайте `Package`:

```bash
kubectl apply -f - <<EOF
apiVersion: cozystack.io/v1alpha1
kind: Package
metadata:
  name: gachinetes.apps
spec:
  variant: default
EOF
```

Команда `cozypkg add gachinetes.apps` создаёт такой же `Package`, но спрашивает вариант в терминале. Вариант один, поэтому нажмите Enter:

```
PackageSource: gachinetes.apps
Available variants:
  1. default
Select variant [1]:
```

`cozypkg` 1.8.1 может спросить и о пакетах самой платформы, которые этому каталогу не нужны, например о `cozystack.keycloak`, и по нажатию Enter установит их. Если вы увидели такой вопрос, нажмите Ctrl-C: до последнего ответа ничего не создаётся. С манифестом `Package` вопросов не будет.

Приложения готовы к заказу, когда эта команда выводит пять строк:

```bash
kubectl get applicationdefinitions | grep gachinetes
```

После этого API-сервер Cozystack перезапускается, чтобы узнать о новых видах объектов; это занимает до трёх минут. Пока он не закончил, заказ может получить ответ `no matches for kind`. Дождитесь окончания:

```bash
until kubectl api-resources --api-group=apps.cozystack.io 2>/dev/null | grep gachinetes; do sleep 5; done
kubectl -n cozy-system rollout status deployment/cozystack-api
```

### Тенанту: заказать кластер

Откройте в каталоге панели категорию **Kubernetes Distributions**, выберите **Gachinetes**, дайте ему имя и нажмите кнопку создания. У всех параметров есть значения по умолчанию.

То же самое манифестом, для тенанта с именем `example`:

```yaml
apiVersion: apps.cozystack.io/v1alpha1
kind: Gachinetes
metadata:
  name: demo
  namespace: tenant-example
spec:
  workers:
    replicas: 1
```

Если не задать `storageClass`, перезапуск виртуальной машины сотрёт её ноду. Если кластер вам важен, прочитайте до первого заказа, [что происходит при перезапуске и как сохранить кассету](marketplace/handbook/README.ru.md#перезапуски-и-как-сохранить-кассету).

### Открыть кластер

Машина control plane готова, когда отвечает API кластера. Это занимает несколько минут, и большая их часть уходит на скачивание:

```bash
kubectl -n tenant-example wait pod -l vm.kubevirt.io/name=gachinetes-demo-cp --for=condition=Ready --timeout=15m
```

Затем подключитесь со своего компьютера через кластер Cozystack. Для этого нужна программа [virtctl](https://kubevirt.io/user-guide/user_workloads/virtctl_client_tool/): команда `kubectl port-forward` не может подключиться к этим виртуальным машинам, потому что адрес пода принадлежит самой машине.

```bash
kubectl -n tenant-example get tenantsecret gachinetes-demo-admin-kubeconfig -o jsonpath='{.data.admin\.svc}' \
  | base64 -d | sed 's#server: .*#server: https://127.0.0.1:6443#' >gachinetes.conf
virtctl -n tenant-example port-forward vmi/gachinetes-demo-cp 6443:6443
```

Чтобы перенаправить порт, нужна роль в тенанте, например `super-admin`. Kubeconfig самого тенанта этого не разрешает.

В другом терминале дождитесь нод:

```bash
kubectl --kubeconfig gachinetes.conf wait node --all --for=condition=Ready --timeout=15m
kubectl --kubeconfig gachinetes.conf get nodes
```

Поды того же тенанта могут пользоваться ключом `admin.svc` из этого Secret без изменений. Чтобы у кластера был собственный внешний адрес, задайте при заказе `external: true` и `host`.

Страница VHS открывается пользователю `gachi`:

```bash
kubectl -n tenant-example get tenantsecret gachinetes-demo-vhs -o jsonpath='{.data.password}' | base64 -d
virtctl -n tenant-example port-forward vmi/gachinetes-demo-cp 8301:8301
```

После этого она доступна по адресу http://127.0.0.1:8301.

### Удалить что-нибудь и вернуть обратно

Скачайте `gachictl`, как [описано ниже](#на-своём-компьютере), и выполните:

```bash
export KUBECONFIG=gachinetes.conf
kubectl create namespace shop
kubectl -n shop create secret generic till --from-literal=pin=300
kubectl delete namespace shop
gachictl undelete ns/shop
kubectl -n shop get secret till
```

### Тенанту: заказать Gym

Пример для кластера, который приложение Kubernetes из Cozystack создало под именем `my-cluster`:

```yaml
apiVersion: apps.cozystack.io/v1alpha1
kind: GachinetesGym
metadata:
  name: demo
  namespace: tenant-example
spec:
  cluster: my-cluster
```

Если в этом кластере Kubernetes старше 1.34, добавьте `scheduler: false`.

### Обновить и удалить

Чтобы обновить каталог, администратор выполняет `cozypkg tap` с новой версией. На нодах уже работающего кластера остаётся тот релиз Gachinetes, с которым их установили.

Тенант удаляет заказ в панели или командой:

```bash
kubectl -n tenant-example delete gachinetes.apps.cozystack.io demo
```

Вместе с заказом удаляются виртуальные машины с дисками, кассета на этих дисках и объекты Secret. Кассета, отправленная в бакет, остаётся в бакете. Администратор убирает приложения из каталога так:

```bash
cozypkg del gachinetes.apps
cozypkg untap gachinetes.apps
```

Сначала удалите заказы: после этих команд ими уже ничто не управляет.

## В любом Kubernetes

### Gym

Нужны Kubernetes 1.34 или новее, Helm 3.8 или новее и права администратора кластера.

```bash
helm install gachinetes-gym oci://ghcr.io/tym83/gachinetes/charts/gachinetes-gym-cluster --version 0.1.0 \
  --namespace gachinetes --create-namespace --wait --timeout 5m
```

В кластере постарше добавьте `--set scheduler=false`. Такую установку мы проверили на 1.31.

Не меняйте имя пространства имён `gachinetes`: на него рассчитаны имена внутри манифестов.

Посмотрите, как два контроллера дерутся за одно поле, и отдайте пояс одному из них:

```bash
kubectl create namespace gym
kubectl -n gym create deployment war --image=registry.k8s.io/pause:3.10
for i in 1 2 3; do
  kubectl -n gym patch deployment war --field-manager=hpa -p '{"spec":{"replicas":3}}'; sleep 2
  kubectl -n gym patch deployment war --field-manager=argocd -p '{"spec":{"replicas":2}}'; sleep 2
done
kubectl get bouts
kubectl apply -f - <<EOF
apiVersion: gym.gachinetes.dev/v1
kind: BeltPolicy
metadata:
  name: war-replicas
spec:
  match: {group: apps, kind: Deployment, namespaces: [gym], names: [war]}
  belts:
    - path: spec.replicas
      holders: {managers: [hpa]}
EOF
sleep 5
kubectl -n gym patch deployment war --field-manager=argocd -p '{"spec":{"replicas":9}}'
```

Последняя команда будет отклонена, и в сообщении будет назван держатель поля.

Команда `helm uninstall gachinetes-gym --namespace gachinetes` удаляет рефери, скедулер, политики и вебхуки. Определения ресурсов остаются в кластере вместе с боями и поясами.

### Справочник и упражнения

```bash
helm install gachinetes-handbook oci://ghcr.io/tym83/gachinetes/charts/gachinetes-handbook --version 0.1.0 \
  --namespace gachinetes-docs --create-namespace --wait
helm install gachinetes-lab oci://ghcr.io/tym83/gachinetes/charts/gachinetes-lab --version 0.1.0 \
  --namespace gachinetes-docs --wait
kubectl -n gachinetes-docs port-forward service/gachinetes-lab 8080:80
```

Упражнения откроются по адресу http://127.0.0.1:8080/lab/. Справочник открывается так же, через `service/gachinetes-handbook`, по пути `/handbook/`.

### Целый кластер Gachinetes

Для него в кластере нужны KubeVirt и ноды с устройством `/dev/kvm`. Если KubeVirt у вас ещё нет:

```bash
kubectl apply --server-side -f https://github.com/kubevirt/kubevirt/releases/download/v1.10.0/kubevirt-operator.yaml
kubectl apply --server-side -f https://github.com/kubevirt/kubevirt/releases/download/v1.10.0/kubevirt-cr.yaml
kubectl -n kubevirt wait kubevirt kubevirt --for=condition=Available --timeout=10m
```

В Kubernetes старше 1.35 отключите ещё и ImageVolume в этом релизе KubeVirt, потому что такие кластеры его не предоставляют:

```bash
kubectl -n kubevirt patch kubevirt kubevirt --type merge \
  -p '{"spec":{"configuration":{"developerConfiguration":{"disabledFeatureGates":["ImageVolume"]}}}}'
```

После этого закажите кластер. Здесь указаны самые маленькие размеры, которые допускает чарт; чтобы взять размеры по умолчанию, уберите последние три параметра:

```bash
helm install gachinetes-demo oci://ghcr.io/tym83/gachinetes/charts/gachinetes --version 0.1.0 \
  --namespace gachinetes-demo --create-namespace \
  --set controlPlane.memory=2Gi --set workers.memory=1536Mi --set workers.cores=1
```

[Откройте кластер](#открыть-кластер) так же, как в Cozystack, но с пространством имён `gachinetes-demo` вместо `tenant-example`. Объекты Secret и Service называются так же. [Параметры](marketplace/handbook/README.ru.md), описанные для Cozystack, — это values того же чарта.

В kind виртуальные машины не могут подключиться к другим подам той же ноды, поэтому worker не присоединяется к кластеру, а `virtctl` не получает соединения. Когда обе машины запустятся, разрешите ноде отвечать на ARP-запросы за свои поды:

```bash
docker exec gachinetes-control-plane sh -c \
  'for f in /proc/sys/net/ipv4/conf/veth*/proxy_arp; do echo 1 >"$f"; done'
```

Команда `helm uninstall gachinetes-demo --namespace gachinetes-demo` удаляет машины, кассету на их дисках и объекты Secret.

## На своём компьютере

В [kind](https://kind.sigs.k8s.io) команды для Gym, справочника и упражнений работают без изменений:

```bash
kind create cluster --name gachinetes --image kindest/node:v1.34.11
```

`gachictl` для Linux, amd64 (для arm64 замените `amd64` во всех именах):

```bash
curl -fsSLO https://github.com/tym83/gachinetes/releases/download/v0.2.0/gachinetes_v0.2.0_linux_amd64.tar.gz
curl -fsSLO https://github.com/tym83/gachinetes/releases/download/v0.2.0/checksums.txt
sha256sum --check --ignore-missing checksums.txt
tar -xzf gachinetes_v0.2.0_linux_amd64.tar.gz --strip-components=1 gachinetes_v0.2.0_linux_amd64/gachictl
sudo install gachictl /usr/local/bin/
```

Для macOS в релизе файлов нет. Если у вас есть [Go](https://go.dev/dl/) 1.26.11 или новее, соберите программу из того же релиза:

```bash
go install github.com/tym83/gachinetes/cmd/gachictl@v0.2.0
```

В кластере без кассеты работают команды `gachictl bouts`, `belts`, `bill`, `why` и `contract`. Командам `rewind`, `history`, `graveyard` и `undelete` нужна кассета.

## Если не получается

**У Deployment или виртуальной машины нет пода.** Квота пространства имён слишком мала. Причина записана в событиях:

```bash
kubectl -n tenant-example get events --field-selector type=Warning
```

Закажите ноды меньшего размера, освободите часть квоты или попросите администратора её увеличить.

**Ноды не появляются.** Прочитайте журнал установки ноды control plane, а затем рабочей ноды `gachinetes-demo-worker-0`:

```bash
kubectl -n tenant-example logs -l vm.kubevirt.io/name=gachinetes-demo-cp -c guest-console-log --tail=-1 | grep gachinetes-bootstrap
```

Если на платформе отключён журнал консоли, такого контейнера нет. Тогда воспользуйтесь [virtctl](https://kubevirt.io/user-guide/user_workloads/virtctl_client_tool/); для этого при заказе кластера нужно было указать в `sshKeys` свой открытый ключ:

```bash
virtctl -n tenant-example ssh ubuntu@vmi/gachinetes-demo-cp -c 'journalctl -u gachinetes-bootstrap'
```

Неудавшаяся установка повторяется, пока не завершится успешно. Машины скачивают файлы с `archive.ubuntu.com`, `dl.k8s.io`, `github.com` и `ghcr.io`; в журнале назван адрес, который не ответил.

**`metadata.annotations: Too long` при установке KubeVirt.** Определение его ресурса слишком велико для обычного `kubectl apply`. Добавьте `--server-side`, как в командах выше.

**Виртуальная машина остаётся в состоянии `Scheduled`, а в её событиях есть `failed to find disk file from ImageVolume`.** KubeVirt пользуется возможностью, которая в кластере отключена. Отключите её и в KubeVirt, как показано выше, и удалите экземпляры машин; они будут созданы заново:

```bash
kubectl -n gachinetes-demo delete vmi --all
```

**`gachi-scheduler needs Kubernetes v1.34 or later`.** С этим сообщением Helm останавливается в кластере постарше. Задайте `scheduler=false`.

**Под из tag team остаётся в состоянии `Pending`.** Команда запускается только тогда, когда места хватает всем её подам. По событиям видно, чего не хватает: участников или места на нодах:

```bash
kubectl -n gym get events --field-selector reason=FailedScheduling
```

**`the tape (tape.gachinetes.dev): the server is currently unable to handle the request`.** После запуска кластера или восстановления из бакета API кассеты начинает отвечать через минуту-две.

**`the tape (tape.gachinetes.dev): the server could not find the requested resource`.** В этом кластере кассеты нет. Она есть только в кластере, который создало приложение Gachinetes.

**`undelete` ничего не находит.** Объект удалили до начала кассеты или после того, как истёк срок хранения. Границы записи показывает команда:

```bash
gachictl tape
```
