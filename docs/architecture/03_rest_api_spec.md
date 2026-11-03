# ExamArena — REST API Specification (v1)

## 1. Global API Conventions

### Base URL
- Production: `https://api.examarena.com/api/v1`
- Local Development: `http://localhost:8080/api/v1`

### Authentication
- Bearer token in HTTP header: `Authorization: Bearer <jwt_access_token>`
- Access Token TTL: 15 minutes.
- Refresh Token TTL: 7 days.

### Standard Response Envelope
All REST endpoints adhere to a standardized JSON envelope:

#### Successful Response (`2xx`)
```json
{
  "success": true,
  "data": { ... },
  "meta": {
    "page": 1,
    "limit": 20,
    "total": 142,
    "total_pages": 8
  }
}
```

#### Error Response (`4xx`, `5xx`)
```json
{
  "success": false,
  "error": {
    "code": "EXAM_NOT_FOUND",
    "message": "The requested examination ID does not exist or is inactive.",
    "details": {
      "field": "exam_id"
    }
  }
}
```

---

## 2. Authentication Endpoints

### 1. Register User
- **POST** `/auth/register`
- **Auth**: Public
- **Request Body**:
```json
{
  "name": "Arjun Kumar",
  "email": "arjun@example.com",
  "password": "Password123!",
  "preferred_language": "en"
}
```
- **Response** (`201 Created`):
```json
{
  "success": true,
  "data": {
    "user": {
      "id": "7f000001-8bf8-16cf-818b-f87c4a1b0001",
      "name": "Arjun Kumar",
      "email": "arjun@example.com",
      "active_exam_id": null,
      "preferred_language": "en",
      "xp": 0,
      "level": 1
    },
    "tokens": {
      "access_token": "eyJhbGciOiJSUzI1NiIsIn...",
      "refresh_token": "d7b49479-7a55-4672-8d76-c5f118120e2e",
      "expires_in": 900
    }
  }
}
```

### 2. Login User
- **POST** `/auth/login`
- **Auth**: Public
- **Request Body**:
```json
{
  "email": "arjun@example.com",
  "password": "Password123!"
}
```
- **Response** (`200 OK`):
```json
{
  "success": true,
  "data": {
    "user": {
      "id": "7f000001-8bf8-16cf-818b-f87c4a1b0001",
      "name": "Arjun Kumar",
      "email": "arjun@example.com",
      "active_exam_id": "c0018a14-38ea-4899-b1d5-b9b5fca58410",
      "preferred_language": "en",
      "xp": 1450,
      "level": 3
    },
    "tokens": {
      "access_token": "eyJhbGciOiJSUzI1NiIsIn...",
      "refresh_token": "e8a91b40-9f12-4d2a-a9e3-e18e38520f92",
      "expires_in": 900
    }
  }
}
```

### 3. Token Refresh
- **POST** `/auth/refresh`
- **Auth**: Public
- **Request Body**:
```json
{
  "refresh_token": "e8a91b40-9f12-4d2a-a9e3-e18e38520f92"
}
```
- **Response** (`200 OK`): Returns new access token and rotated refresh token.

### 4. Logout
- **POST** `/auth/logout`
- **Auth**: Bearer Token
- **Request Body**:
```json
{
  "refresh_token": "e8a91b40-9f12-4d2a-a9e3-e18e38520f92"
}
```

---

## 3. User & Exam Preference Endpoints

### 1. Get Current User Profile
- **GET** `/users/me`
- **Auth**: Bearer Token
- **Response** (`200 OK`):
```json
{
  "success": true,
  "data": {
    "id": "7f000001-8bf8-16cf-818b-f87c4a1b0001",
    "name": "Arjun Kumar",
    "email": "arjun@example.com",
    "avatar_url": "https://storage.googleapis.com/examarena-media/avatars/user1.png",
    "active_exam": {
      "id": "c0018a14-38ea-4899-b1d5-b9b5fca58410",
      "name": "SSC CGL",
      "category": "SSC",
      "user_rating": 1240,
      "win_streak": 3
    },
    "xp": 1450,
    "level": 3
  }
}
```

### 2. Switch Active Exam
- **PATCH** `/users/me/active-exam`
- **Auth**: Bearer Token
- **Business Logic Enforced**:
  1. Validates `exam_id` exists and is `status = 'ACTIVE'`.
  2. Cancels & invalidates any active matchmaking queue tickets in Redis for this user.
  3. Aborts/rejects pending friend challenges associated with the old exam.
  4. Updates `users.active_exam_id`.
  5. Initializes `user_ratings` row (1200 Elo) for the new exam if first time selected.
  6. Historical battles remain untouched.
- **Request Body**:
```json
{
  "exam_id": "c0018a14-38ea-4899-b1d5-b9b5fca58410"
}
```
- **Response** (`200 OK`):
```json
{
  "success": true,
  "data": {
    "active_exam_id": "c0018a14-38ea-4899-b1d5-b9b5fca58410",
    "exam_name": "SSC CGL",
    "rating": 1200
  }
}
```

---

## 4. Exams & Catalog Endpoints

### 1. List Available Exams (Grouped by Category)
- **GET** `/exams`
- **Auth**: Public or Bearer Token
- **Response** (`200 OK`):
```json
{
  "success": true,
  "data": [
    {
      "category": "SSC",
      "exams": [
        { "id": "c0018a14-38ea-4899-b1d5-b9b5fca58410", "name": "SSC CGL", "description": "Combined Graduate Level Examination" },
        { "id": "d1129b25-49fa-5901-c2e6-c0c6adb69521", "name": "SSC CHSL", "description": "Combined Higher Secondary Level" }
      ]
    },
    {
      "category": "Railway",
      "exams": [
        { "id": "e2230c36-50ab-6012-d3f7-d1d7bec70632", "name": "RRB NTPC", "description": "Non-Technical Popular Categories" }
      ]
    }
  ]
}
```

---

## 5. Matchmaking Endpoints

### 1. Join Matchmaking Queue
- **POST** `/matchmaking/join`
- **Auth**: Bearer Token
- **Request Body**:
```json
{
  "game_mode": "QUICK_DUEL"
}
```
- **Response** (`200 OK`):
```json
{
  "success": true,
  "data": {
    "ticket_id": "queue-ticket-88123-fa12",
    "exam_id": "c0018a14-38ea-4899-b1d5-b9b5fca58410",
    "game_mode": "QUICK_DUEL",
    "current_rating": 1240,
    "status": "QUEUED",
    "estimated_wait_seconds": 3
  }
}
```

### 2. Cancel Matchmaking
- **DELETE** `/matchmaking/cancel`
- **Auth**: Bearer Token
- **Response** (`200 OK`):
```json
{
  "success": true,
  "data": {
    "status": "CANCELLED"
  }
}
```

---

## 6. Battles & Results Endpoints

### 1. Get Battle Metadata
- **GET** `/battles/:id`
- **Auth**: Bearer Token (Player must be participant)

### 2. Get Post-Battle Comprehensive Review
- **GET** `/battles/:id/result`
- **Auth**: Bearer Token
- **Response** (`200 OK`):
```json
{
  "success": true,
  "data": {
    "battle_id": "8b321a44-8850-4822-a521-b452817491bb",
    "exam_id": "c0018a14-38ea-4899-b1d5-b9b5fca58410",
    "exam_name": "SSC CGL",
    "game_mode": "QUICK_DUEL",
    "winner_id": "7f000001-8bf8-16cf-818b-f87c4a1b0001",
    "your_score": 420.50,
    "opponent_score": 310.00,
    "rating_change": 18,
    "new_rating": 1258,
    "xp_earned": 120,
    "questions": [
      {
        "sequence_number": 1,
        "question_text": "Select the synonym of 'CANDID':",
        "explanation": "'Candid' means truthful and straightforward; frank.",
        "correct_option_id": "opt-2",
        "your_answer": {
          "selected_option_id": "opt-2",
          "is_correct": true,
          "response_time_ms": 1420,
          "score_awarded": 100.00,
          "speed_bonus": 38.00
        },
        "opponent_answer": {
          "is_correct": true,
          "response_time_ms": 3100,
          "score_awarded": 100.00,
          "speed_bonus": 15.00
        }
      }
    ]
  }
}
```

---

## 7. Leaderboards & Analytics Endpoints

- **GET** `/leaderboards/global?page=1&limit=20` (XP Rankings)
- **GET** `/leaderboards/exams/:exam_id?period=all_time&page=1&limit=20` (Elo Rating Rankings)
- **GET** `/analytics/me` (Win rate, total duels, accuracy %, average response time ms)
- **GET** `/analytics/topics` (Subject & topic accuracy, identifies weak topics for practice)

---

## 8. Admin Management Endpoints

All admin endpoints require role `SUPER_ADMIN` or `ADMIN` and write an immutable record into `audit_logs`:
- **POST** `/admin/exams`: Create exam
- **POST** `/admin/questions`: Create question with options and mappings
- **POST** `/admin/questions/import`: Bulk upload CSV/Excel questions
- **GET** `/admin/questions/import/:job_id`: View validation report and publish
- **PATCH** `/admin/questions/:id/publish`: Change question state to `PUBLISHED`

