# How Floci Works in This Project

Floci is a local AWS emulator (alternative to LocalStack): one container exposes
**every** emulated service on a single HTTP port (`4566`). MIT-licensed, ~90 MB
image, ~13 MiB RAM idle, ~24 ms boot. State lives in-process (mount a volume to
persist across restarts).

## How clients reach Floci

In `main.go` all three SDK clients are pointed at the same URL:

```go
ddb  := dynamodb.NewFromConfig(cfg, applyEndpointDDB(endpoint))  // http://floci:4566
snsc := sns.NewFromConfig(cfg,      applyEndpointSNS(endpoint))  // http://floci:4566
sqsc := sqs.NewFromConfig(cfg,      applyEndpointSQS(endpoint))  // http://floci:4566
```

Credentials still must exist (the SDK refuses to sign without them) but Floci
doesn't validate them — `AWS_ACCESS_KEY_ID=test` works.

## How Floci routes a single endpoint to the right service

The hostname is **not** how dispatch works. The service identity is encoded
inside the HTTP request itself, in three layers, and the AWS SDK fills them in
differently per client:

### 1. SigV4 credential scope (the `Authorization` header)

Every signed AWS call includes a credential scope of the form:

```
<date>/<region>/<service>/aws4_request
```

So one TCP connection to `floci:4566` carries headers like:

```
Authorization: AWS4-HMAC-SHA256 Credential=test/20260513/us-east-1/dynamodb/aws4_request, ...
Authorization: AWS4-HMAC-SHA256 Credential=test/20260513/us-east-1/sns/aws4_request,      ...
Authorization: AWS4-HMAC-SHA256 Credential=test/20260513/us-east-1/sqs/aws4_request,      ...
```

The SDK knows which scope to sign with because **you imported the per-service
package** (`service/dynamodb`, `service/sns`, `service/sqs`) — each is generated
with its service code hardcoded into the signer. Floci just reads that field.

### 2. The protocol envelope

The three services don't even speak the same HTTP protocol:

- **DynamoDB** uses AWS JSON 1.0 RPC; the operation lives in a header:
  ```
  POST / HTTP/1.1
  X-Amz-Target: DynamoDB_20120810.PutItem
  Content-Type: application/x-amz-json-1.0
  { "TableName": "transactions", "Item": { ... } }
  ```
  Sent by `r.db.PutItem(ctx, ...)` in `internal/repository/income.go`.

- **SNS** uses the older AWS Query protocol (form-encoded, `Action=…`):
  ```
  POST / HTTP/1.1
  Content-Type: application/x-www-form-urlencoded
  Action=Publish&TopicArn=arn:aws:sns:us-east-1:000000000000:transactions&Message=...
  ```
  Sent by `p.sns.Publish(...)` in `internal/publisher/publisher.go`.

- **SQS** also uses Query, with the account+queue in the path:
  ```
  POST /000000000000/transactions HTTP/1.1
  Action=ReceiveMessage&MaxNumberOfMessages=10&WaitTimeSeconds=10
  ```
  Sent by `w.sqs.ReceiveMessage(...)` in `internal/worker/worker.go`.

### 3. Returned identifiers carry the routing back

`ensureMessaging` returns:

```
topic = arn:aws:sns:us-east-1:000000000000:transactions
queue = http://floci:4566/000000000000/transactions
```

Those handles get passed on every subsequent call (`Publish(TopicArn: ...)`,
`ReceiveMessage(QueueUrl: ...)`). The queue URL points back at the same Floci
endpoint with the right path — SQS routing is partly URL-based.

### Inside Floci, dispatch is roughly:

```
service := credentialScope(Authorization).service    // "dynamodb" | "sns" | "sqs"
op      := xAmzTarget OR formAction OR derivedFromPath
backend[service].handle(op, body)
```

## End-to-end flow in this project

```mermaid
sequenceDiagram
    autonumber
    actor C as curl

    box rgb(235,245,255) API container (Go)
      participant H as handler (gin)
      participant U as usecases
      participant P as publisher (SNS client)
      participant R as repository (DDB client)
      participant W as worker (SQS client)
    end

    box rgb(255,245,225) Floci :4566
      participant D as Dispatcher<br/>reads SigV4 scope
      participant SNS as SNS engine
      participant SQS as SQS engine
      participant DDB as DDB engine
    end

    Note over H,W: All SDK clients share BaseEndpoint=http://floci:4566.<br/>Each request is SigV4-signed with its own service scope:<br/>.../dynamodb/... .../sns/... .../sqs/...

    rect rgb(240,255,240)
    Note over H,DDB: 1. Bootstrap (main.go)
    R->>D: POST / X-Amz-Target=DDB.CreateTable (scope=dynamodb)
    D->>DDB: route by scope
    DDB-->>R: ok
    P->>D: POST / Action=CreateTopic (scope=sns)
    D->>SNS: route
    SNS-->>P: TopicArn=arn:aws:sns:...:transactions
    W->>D: POST / Action=CreateQueue (scope=sqs)
    D->>SQS: route
    SQS-->>W: QueueUrl=http://floci:4566/000.../transactions
    P->>D: Action=Subscribe(topic→queueArn, RawMessageDelivery=true)
    D->>SNS: route
    SNS->>SNS: record fanout (in-process)
    end

    rect rgb(240,248,255)
    Note over C,DDB: 2. Async write — POST /income {"amount":100}
    C->>H: HTTP POST /income
    H->>U: Income.Execute(ctx, 100)
    U->>P: PublishIncome(ctx, 100)
    P->>D: POST / Action=Publish<br/>Message={"type":"income","amount":100} (scope=sns)
    D->>SNS: route
    SNS-)SQS: enqueue raw body on subscribed queue
    SNS-->>P: 200 MessageId
    P-->>U: nil
    U-->>H: nil
    H-->>C: 201 Created (~2 ms)
    end

    rect rgb(255,248,240)
    Note over W,DDB: 3. Worker loop (background goroutine)
    W->>D: POST /000.../transactions Action=ReceiveMessage WaitTime=10 (scope=sqs)
    D->>SQS: route
    SQS-->>W: [{Body:'{"type":"income","amount":100}', ReceiptHandle}]
    W->>R: SaveIncome(ctx, 100)
    R->>D: POST / X-Amz-Target=DDB.PutItem (scope=dynamodb)
    D->>DDB: route
    DDB-->>R: ok
    R-->>W: nil
    W->>D: Action=DeleteMessage(ReceiptHandle) (scope=sqs)
    D->>SQS: route
    SQS-->>W: ok
    end

    rect rgb(255,245,250)
    Note over C,DDB: 4. Sync read — GET /balance
    C->>H: HTTP GET /balance
    H->>U: Balance.Execute(ctx)
    U->>R: GetBalance(ctx)
    R->>D: POST / X-Amz-Target=DDB.Scan (scope=dynamodb)
    D->>DDB: route
    DDB-->>R: items
    R-->>H: sum(income) - sum(outcome)
    H-->>C: 200 {"balance":100}
    end
```

## Key things to notice

- **Single endpoint, multi-service dispatch.** Every arrow into the Dispatcher
  lands on the same TCP socket. The dispatcher reads the SigV4 credential scope
  to pick a backend; the protocol envelope picks the operation.
- **SNS→SQS is in-process** (the `-)` arrow). When `Publish` arrives, SNS
  walks its subscription table and pushes the body onto the queue's in-memory
  buffer — no HTTP between SNS and SQS. That's why fanout has ~zero latency.
- **`RawMessageDelivery=true`** on the subscription means the worker receives
  the original `{"type":"income","amount":100}` payload instead of an SNS
  envelope JSON wrapping it.
- **Async vs sync paths are separate.** Writes return as soon as SNS accepts
  the message; the DynamoDB write happens later via the worker. Reads bypass
  the queue entirely and hit DynamoDB directly through the repository.
- **No Floci-specific code anywhere.** Swap `AWS_ENDPOINT_URL` and the same
  binary talks to real AWS.
