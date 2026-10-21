# Beauty Source Inteligencia de inventario

Un sistema distribuido para consultar productos, inventario y métricas de Beauty Source, la empresa en la que trabajo actualmente. Ya se que no es un tema de ciberseguridad pero prefiero hacerlo con algo que si me interese aplicando lo que vimos

## Ejecutar el proyecto

```bash
docker compose up --build
```

- Frontend: http://localhost:8081
- Middleware: http://localhost:8082
- PostgreSQL: localhost:5432

## Arquitectura

Cada servicio en su propio contenedor de Docker

- *Frontend:* ver métricas y consultar productos
- *Middleware:* tomas las peticiones y las redirige al servicio que le toca
- *Products:* información de los productos
- *Inventory:* existencias de cada producto
- *Analytics:* indicadores de inventario, acá esta lo realmente útil para la empresa, ahorita es muy sencillo
- *Load Balancer* reparte las peticiones de productos entre dos instancias (2 backends), con esta aplicación tan sencilla no aplicaría pero en producción si
- *PostgreSQL:* base de datos de productos e inventario


```text
Frontend
   |
   v
Middleware
   |
   +---- /product ----> Load Balancer ----> backend-1
   |                         |
   |                         +------------> backend-2
   |
   +---- /inventory --> Inventory
   |
   +---- /analytics --> Analytics
                              |
                              v
                          PostgreSQL
```

## Service Discovery

No quise meter algo complicado sino que usa el DNS interno de Docker Compose como para Service Discovery.

Cada servicio se comunica usando sus dentro de la red de Docker. Así:

```text
http://inventory:8080
http://analytics:8080
http://load-balancer:8080
```

No usa direcciones IP fijas sino que Docker resuelve automáticamente el nombre de cada servicio a la dirección que le corresponde en la red

## Load Balancing

Load balancing aplicado a consultas de productos con dos instancias de backend en contenedores separados. Alterna entre 1 y 2

```text
Petición 1 -> backend-1
Petición 2 -> backend-2
Petición 3 -> backend-1
Petición 4 -> backend-2
```
## Ejecución automatizada

En Windows, el proyecto también puede iniciarse automáticamente con el siguiente comando:

```powershell
.\inicio.ps1
```

El script levanta los contenedores, dice si ya iniciaron los servicios y verifica automáticamente que cada uno funciona (Middleware, Products, Inventory y Analytics).

## Nginx Reverse Proxy y Load Balancer

Se agregó Nginx como Reverse Proxy y Load Balancer, Nginx se ejecuta en un contenedor independiente y recibe las peticiones del frontend en el puerto 8083

Según la ruta dirige las peticiones a los microservicios:

- `/product` → Products
- `/inventory` → Inventory
- `/analytics` → Analytics

Para Products se configuraron dos (`backend-1` y `backend-2`). Nginx distribuye las solicitudes con Round Robin, alternando entre ambas. La configuración está en la carpeta `nginx-gateway`

### Arquitectura

```text
Frontend (8081)
      |
      v
Nginx Gateway (8083)
      |
      |--- /product ---> backend-1
      |             |
      |             +--> backend-2
      |
      |--- /inventory --> Inventory
      |
      +--- /analytics --> Analytics
```

Los microservicios utilizan PostgreSQL como base de datos

no quité el Middleware y el Load Balancer de antes aunque ya no se usan.

### Pruebas

probé con solicitudes HTTP a Products, Inventory y Analytics. También se realizaron seis solicitudes consecutivas a Products, verificando que Nginx manda las peticiones entre `backend-1` y `backend-2`.


## Implementación de GRPC y Protobuf

Se implementó gRPC con Protocol Buffers para que se puedieran comunicar el load balancer y los backends

### Arquitectura

Frontend → Nginx Gateway (HTTP) → Load Balancer → gRPC → backend-1 / backend-2 → PostgreSQL

- El Load Balancer consulta Consul para descubrir la salud de los backends
- Sigue usando Round Robin para distribuir solicitudes
- Los backends utilizan HTTP en el puerto 8080 y gRPC en el 50051
- `proto/products.proto` define el servicio `ProductService` y el método `GetProduct`
- Se utiliza Protobuf para enviar el ID del producto y recibir sus datos

### Pruebas con grpcurl


**1. Listar servicios GRPC**

```powershell
grpcurl -plaintext localhost:50051 list
```
Se identificó `ProductService` y los servicios de GRPC

**2. Consultar backend-1**

```powershell
grpcurl -plaintext -d '{\"id\":3}' localhost:50051 ProductService/GetProduct
```

producto ID 3, SKU 91008.0, marca Ouidad e instancia `backend-1`

**3. Consultar backend-2**

```powershell
grpcurl -plaintext -d '{\"id\":3}' localhost:50052 ProductService/GetProduct
```

Mismo producto con la instancia `backend-2`

### Prueba de balanceo con GRPC

Se realizaron seis solicitudes seguidas a `http://localhost:8083/product?id=3`

Resultados:

| Solicitud | HTTP | Backend |
|---|---|---|
| 1 | 200 | backend-1 |
| 2 | 200 | backend-2 |
| 3 | 200 | backend-1 |
| 4 | 200 | backend-2 |
| 5 | 200 | backend-1 |
| 6 | 200 | backend-2 |

Los registros del Load Balancer confirman que se mandan con GRPC al puerto 50051

### Prueba de tolerancia a fallos

Se detuvo `backend-2` con:

```powershell
docker compose stop backend-2
```

4 solicitudes nuevas y todas responden HTTP 200 desde `backend-1`

Se vuelve a iniciar `backend-2`

```powershell
docker compose start backend-2
```

Los registros confirman su registro automático en Consul y el inicio del servidor GRPC

