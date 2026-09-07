import re

with open("engines/executor/internal/engine/executor.go", "r") as f:
    content = f.read()

content = content.replace("var currentAuthStatus string\n\terr = tx2.QueryRowContext(resCtx, `SELECT status FROM execution_authorizations WHERE execution_id = $1 FOR UPDATE`, execID).Scan(&currentAuthStatus)", 
"""var authStatusTx2 string
	err = tx2.QueryRowContext(resCtx, `SELECT status FROM execution_authorizations WHERE execution_id = $1 FOR UPDATE`, execID).Scan(&authStatusTx2)""")
content = content.replace("currentAuthStatus !=", "authStatusTx2 !=")
content = content.replace("currentAuthStatus,", "authStatusTx2,")
content = content.replace("currentAuthStatus ==", "authStatusTx2 ==")
content = content.replace("+currentAuthStatus,", "+authStatusTx2,")

with open("engines/executor/internal/engine/executor.go", "w") as f:
    f.write(content)
