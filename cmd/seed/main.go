// Command seed populates the database with sample data for local testing.
//
// It is idempotent: each run deletes the demo providers (cascading to all their
// content) and recreates everything, so you always get the same fixed provider
// IDs to use in X-Provider-ID headers.
//
// Content is created through the store — i.e. through the same RLS-scoped
// transactions the API uses — so the seed also exercises tenant isolation and
// the composite-foreign-key constraints.
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"

	"course-service/internal/domain"
	"course-service/internal/store"
	"course-service/internal/tenant"
)

// Fixed demo tenants. These UUIDs are stable so they can be pasted into
// requests and referenced from the README.
const (
	providerA = "11111111-1111-1111-1111-111111111111"
	providerB = "22222222-2222-2222-2222-222222222222"
	providerC = "33333333-3333-3333-3333-333333333333"
)

func main() {
	if err := run(); err != nil {
		log.Fatalf("seed failed: %v", err)
	}
}

func run() error {
	dbURL := envOr("DATABASE_URL", "postgres://app_user:securepassword@localhost:5432/course_service?sslmode=disable")

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	st := store.New(pool)
	if err := st.Migrate(ctx); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}

	// Reset demo data. Deleting the provider cascades to its courses, chapters,
	// lessons and videos via ON DELETE CASCADE. providers has no RLS.
	if _, err := pool.Exec(ctx, `DELETE FROM providers WHERE id = ANY($1)`, []string{providerA, providerB, providerC}); err != nil {
		return fmt.Errorf("reset: %w", err)
	}

	if err := seedProvider(ctx, pool, st, providerA, "Acme Academy", acmeCatalog()); err != nil {
		return err
	}
	if err := seedProvider(ctx, pool, st, providerB, "Globex Learning", globexCatalog()); err != nil {
		return err
	}
	if err := seedProvider(ctx, pool, st, providerC, "Tralgo LLC", tralgoCatalog()); err != nil {
		return err
	}

	printSummary()
	return nil
}

// --- declarative seed model -------------------------------------------------

type videoSeed struct {
	title    string
	fileID   string
	subtitle string
}

type lessonSeed struct {
	title string
	video *videoSeed
}

type chapterSeed struct {
	title    string
	lessons  []lessonSeed
	children []chapterSeed
}

type courseSeed struct {
	title       string
	description string
	chapters    []chapterSeed
}

func seedProvider(ctx context.Context, pool *pgxpool.Pool, st *store.Store, id, name string, courses []courseSeed) error {
	if _, err := pool.Exec(ctx, `INSERT INTO providers (id, name) VALUES ($1, $2)`, id, name); err != nil {
		return fmt.Errorf("insert provider %s: %w", name, err)
	}

	tctx := tenant.WithProviderID(ctx, id)
	for _, cs := range courses {
		course := &domain.Course{Title: cs.title, Description: cs.description}
		if err := st.CreateCourse(tctx, course); err != nil {
			return fmt.Errorf("create course %q: %w", cs.title, err)
		}
		if err := insertChapters(tctx, st, course.ID, nil, cs.chapters); err != nil {
			return err
		}
	}
	return nil
}

// insertChapters walks the chapter tree depth-first, inserting each chapter
// under its parent (nil parent = top-level), along with its lessons and any
// attached video metadata.
func insertChapters(ctx context.Context, st *store.Store, courseID string, parentID *string, chapters []chapterSeed) error {
	for i, cs := range chapters {
		ch := &domain.Chapter{
			CourseID:  courseID,
			ParentID:  parentID,
			Title:     cs.title,
			SortOrder: int32(i + 1),
		}
		if err := st.CreateChapter(ctx, ch); err != nil {
			return fmt.Errorf("create chapter %q: %w", cs.title, err)
		}

		for j, ls := range cs.lessons {
			lesson := &domain.Lesson{ChapterID: ch.ID, Title: ls.title, SortOrder: int32(j + 1)}
			if err := st.CreateLesson(ctx, lesson); err != nil {
				return fmt.Errorf("create lesson %q: %w", ls.title, err)
			}
			if ls.video != nil {
				v := &domain.VideoMetadata{
					LessonID:     lesson.ID,
					Title:        ls.video.title,
					FileID:       ls.video.fileID,
					SubtitleText: ls.video.subtitle,
				}
				if err := st.CreateVideoMetadata(ctx, v); err != nil {
					return fmt.Errorf("create video for %q: %w", ls.title, err)
				}
			}
		}

		if err := insertChapters(ctx, st, courseID, &ch.ID, cs.children); err != nil {
			return err
		}
	}
	return nil
}

// --- the actual sample catalogs ---------------------------------------------

func acmeCatalog() []courseSeed {
	return []courseSeed{
		{
			title:       "Go Fundamentals",
			description: "A hands-on introduction to the Go programming language.",
			chapters: []chapterSeed{
				{
					title: "Getting Started",
					children: []chapterSeed{
						{
							title: "Installation",
							lessons: []lessonSeed{
								{title: "Installing the toolchain", video: &videoSeed{
									title:    "Installing Go",
									fileID:   "vid_acme_install",
									subtitle: "In this lesson we download and install the Go toolchain on macOS, Linux and Windows.",
								}},
								{title: "Your first module"},
							},
						},
						{
							title: "Hello, World",
							lessons: []lessonSeed{
								{title: "Writing main()", video: &videoSeed{
									title:    "Hello World in Go",
									fileID:   "vid_acme_hello",
									subtitle: "We write, build and run a minimal Go program that prints hello world to the console.",
								}},
							},
						},
					},
				},
				{
					title: "Language Basics",
					children: []chapterSeed{
						{
							title: "Variables and Types",
							lessons: []lessonSeed{
								{title: "Declaring variables"},
								{title: "Constants and iota"},
							},
						},
						{
							title: "Control Flow",
							lessons: []lessonSeed{
								{title: "if, for and switch", video: &videoSeed{
									title:    "Control Flow in Go",
									fileID:   "vid_acme_flow",
									subtitle: "A tour of Go's if, for and switch statements with practical examples.",
								}},
							},
						},
					},
				},
			},
		},
		{
			title:       "Databases with PostgreSQL",
			description: "Designing and querying relational data in PostgreSQL.",
			chapters: []chapterSeed{
				{
					title: "Modelling Data",
					lessons: []lessonSeed{
						{title: "Tables and constraints"},
						{title: "Indexes"},
					},
				},
				{
					title: "Row Level Security",
					lessons: []lessonSeed{
						{title: "Policies and tenancy", video: &videoSeed{
							title:    "Multi-tenant RLS",
							fileID:   "vid_acme_rls",
							subtitle: "How row level security isolates tenants by binding a session variable per transaction.",
						}},
					},
				},
			},
		},
	}
}

func globexCatalog() []courseSeed {
	return []courseSeed{
		{
			title:       "Introduction to Kubernetes",
			description: "Container orchestration from first principles.",
			chapters: []chapterSeed{
				{
					title: "Core Concepts",
					children: []chapterSeed{
						{
							title: "Pods and Deployments",
							lessons: []lessonSeed{
								{title: "Running your first pod", video: &videoSeed{
									title:    "Your First Pod",
									fileID:   "vid_globex_pod",
									subtitle: "We deploy a single pod to a local cluster and inspect its lifecycle.",
								}},
								{title: "Scaling with deployments"},
							},
						},
						{
							title: "Services and Networking",
							lessons: []lessonSeed{
								{title: "Exposing a service"},
							},
						},
					},
				},
			},
		},
	}
}

func tralgoCatalog() []courseSeed {
	return []courseSeed{
		{
			title:       "Trading Fundamentals",
			description: "Learn how to trade: markets, orders, risk and a first strategy.",
			chapters: []chapterSeed{
				{
					title: "Markets and Instruments",
					children: []chapterSeed{
						{
							title: "How Markets Work",
							lessons: []lessonSeed{
								{title: "Exchanges, brokers and the order book", video: &videoSeed{
									title:    "Anatomy of the Order Book",
									fileID:   "vid_tralgo_orderbook",
									subtitle: "We walk through bids, asks and the spread, and see how a limit order book matches buyers and sellers.",
								}},
								{title: "Asset classes: stocks, FX, futures and crypto"},
							},
						},
						{
							title: "Order Types",
							lessons: []lessonSeed{
								{title: "Market vs limit orders", video: &videoSeed{
									title:    "Market and Limit Orders",
									fileID:   "vid_tralgo_orders",
									subtitle: "When to cross the spread with a market order versus resting a limit order, and the trade-offs of each.",
								}},
								{title: "Stop-loss and take-profit"},
							},
						},
					},
				},
				{
					title: "Risk Management",
					children: []chapterSeed{
						{
							title: "Position Sizing",
							lessons: []lessonSeed{
								{title: "Risk per trade and the 1% rule", video: &videoSeed{
									title:    "Sizing Positions by Risk",
									fileID:   "vid_tralgo_sizing",
									subtitle: "Size every position from the money you are willing to lose, not from the capital you want to deploy.",
								}},
								{title: "Risk-reward and expectancy"},
							},
						},
						{
							title: "Drawdowns and Psychology",
							lessons: []lessonSeed{
								{title: "Surviving losing streaks"},
							},
						},
					},
				},
			},
		},
		{
			title:       "Algorithmic Trading with Go",
			description: "Build, backtest and run automated trading strategies in Go.",
			chapters: []chapterSeed{
				{
					title: "Market Data Pipelines",
					lessons: []lessonSeed{
						{title: "Streaming quotes over WebSocket", video: &videoSeed{
							title:    "Ingesting Live Market Data",
							fileID:   "vid_tralgo_marketdata",
							subtitle: "Connecting to an exchange WebSocket feed and normalising ticks into candles for a strategy to consume.",
						}},
						{title: "Storing time-series data"},
					},
				},
				{
					title: "Strategy and Backtesting",
					children: []chapterSeed{
						{
							title: "A Moving-Average Crossover",
							lessons: []lessonSeed{
								{title: "Implementing the signal", video: &videoSeed{
									title:    "Moving-Average Crossover Strategy",
									fileID:   "vid_tralgo_macross",
									subtitle: "We code a simple moving-average crossover: go long when the fast MA crosses above the slow MA.",
								}},
								{title: "Backtesting on historical data"},
							},
						},
						{
							title: "Going Live",
							lessons: []lessonSeed{
								{title: "Paper trading and execution", video: &videoSeed{
									title:    "From Backtest to Paper Trading",
									fileID:   "vid_tralgo_paper",
									subtitle: "Wiring the strategy to a broker API in paper-trading mode before risking real capital.",
								}},
							},
						},
					},
				},
			},
		},
	}
}

// --- output -----------------------------------------------------------------

func printSummary() {
	fmt.Print(`
Seed complete.

  Provider A  Acme Academy      ` + providerA + `
              - Go Fundamentals (nested chapters, lessons, videos)
              - Databases with PostgreSQL

  Provider B  Globex Learning   ` + providerB + `
              - Introduction to Kubernetes

  Provider C  Tralgo LLC        ` + providerC + `
              - Trading Fundamentals (nested chapters, lessons, videos)
              - Algorithmic Trading with Go

Try it (with the server running on :8080):

  # list Provider A's courses
  curl -s -H "X-Provider-ID: ` + providerA + `" http://localhost:8080/courses | jq

  # fetch the chapter tree of the first course
  CID=$(curl -s -H "X-Provider-ID: ` + providerA + `" http://localhost:8080/courses | jq -r '.[0].id')
  curl -s -H "X-Provider-ID: ` + providerA + `" http://localhost:8080/courses/$CID/tree | jq

  # tenant isolation: Provider B cannot see that course (404)
  curl -s -o /dev/null -w '%{http_code}\n' -H "X-Provider-ID: ` + providerB + `" http://localhost:8080/courses/$CID

`)
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
