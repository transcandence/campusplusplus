### Student (sara.benali@campus.ma)

```json
{
  "email": "sara.benali@campus.ma",
  "password": "Sara@benali1234"
}
```

#### Post-response script (to save tokens)

```javascript
pm.test("200", () => pm.response.to.have.status(200));
const json = pm.response.json();
pm.environment.set("SARA_TOKEN", json.accessToken);
pm.environment.set("SARA_REFRESH", json.refreshToken);
```

### Worker (worker@campus.ma)

```json
{
  "email": "worker@campus.ma",
  "password": "Worker@123456"
}
```

#### Post-response script

```javascript
pm.test("200", () => pm.response.to.have.status(200));
pm.environment.set("WORKER_TOKEN", pm.response.json().accessToken);
```

### Manager (manager@campus.ma)

```json
{
  "email": "manager@campus.ma",
  "password": "Manager@123456"
}
```

#### Post-response script

```javascript
pm.test("200", () => pm.response.to.have.status(200));
pm.environment.set("MANAGER_TOKEN", pm.response.json().accessToken);
```

### Supervisor (supervisor@campus.ma)

```json
{
  "email": "supervisor@campus.ma",
  "password": "Supervisor@123456"
}
```

#### Post-response script

```javascript
pm.test("200", () => pm.response.to.have.status(200));
pm.environment.set("SUPERVISOR_TOKEN", pm.response.json().accessToken);
```
