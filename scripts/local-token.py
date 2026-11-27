#!/usr/bin/env python3
"""Genera un JWT HS256 para el entorno LOCAL (sin dependencias externas).

Uso: LOCAL_JWT_SECRET=... local-token.py USER_ID EMAIL PROFILE_ID TEAM PERSON [DIAS]
Imprime 3 lineas: token, sha256(token) y jti.
"""
import base64
import hashlib
import hmac
import json
import os
import sys
import time
import uuid


def b64(data: bytes) -> str:
    return base64.urlsafe_b64encode(data).rstrip(b"=").decode()


def main() -> None:
    user_id, email, profile_id, team, person = sys.argv[1:6]
    days = int(sys.argv[6]) if len(sys.argv) > 6 else 30
    secret = os.environ["LOCAL_JWT_SECRET"].encode()

    now = int(time.time())
    jti = str(uuid.uuid4())
    claims = {
        "user_id": user_id,
        "email": email,
        "default_inference_profile": profile_id,
        "team": team,
        "person": person,
        "iss": "identity-manager",
        "sub": user_id,
        "aud": ["bedrock-proxy"],
        "exp": now + days * 86400,
        "iat": now,
        "jti": jti,
    }
    header = {"alg": "HS256", "typ": "JWT"}
    signing_input = ".".join(
        b64(json.dumps(p, separators=(",", ":")).encode()) for p in (header, claims)
    )
    signature = b64(hmac.new(secret, signing_input.encode(), hashlib.sha256).digest())
    token = f"{signing_input}.{signature}"

    print(token)
    print(hashlib.sha256(token.encode()).hexdigest())
    print(jti)


if __name__ == "__main__":
    main()
