// @title           Shiraz Metro API
// @version         2.0
// @description     REST API for Shiraz Metro — lines, stations, schedules, fares, and network info.
// @contact.name    Shiraz Metro
// @contact.email   info@shirazmetro.ir
// @host            localhost:8080
// @BasePath        /api/v2
// @schemes         http https

package main

import (
	"fmt"
	"log"

	_ "shirazMetro/docs"
	"shirazMetro/internal/configs"
	"shirazMetro/internal/routes"
	"shirazMetro/internal/services"

	fiberSwagger "github.com/gofiber/swagger"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
)

func main() {

	if err := configs.LoadEnv(); err != nil {
		log.Fatalf("env error: %v", err)
	}

	if err := configs.LoadSchedule(); err != nil {
		log.Fatalf("schedule error: %v", err)
	}

	if err := configs.LoadLineOneStations(); err != nil {
		log.Fatalf("line 1 stations error: %v", err)
	}

	if err := configs.LoadLineTwoStations(); err != nil {
		log.Fatalf("line 2 stations error: %v", err)
	}

	if err := configs.LoadLines(); err != nil {
		log.Fatalf("lines error: %v", err)
	}

	if err := configs.LoadFares(); err != nil {
		log.Fatalf("fares error: %v", err)
	}

	if err := configs.LoadNetworkInfo(); err != nil {
		log.Fatalf("network info error: %v", err)
	}

	services.StartNominatimCache()

	app := fiber.New()

	app.Use(cors.New())

	app.Get("/", func(c *fiber.Ctx) error {
		return c.SendString(`
	*++++++++++++*        
     *++++++++++++++++++*     
   *++++++++++++++++++++++*   
  ++++++++++      *++++++++*  
 ++++++++            ++++++++ 
*+++++++    ++++++    *++++++*
+++++++   +<Shiraz>*   +++++++
+++++++   *+<Metro>+*   *++++++
+++++++   *++<API>+++   +++++++
+++++++    +++++++++   +++++++
++++++++    ++++++    ++++++++
 ++++++++*           ++++++++ 
  *+++++++++      *++++++++*  
   *++++++++++++++++++++++*   
     *++++++++++++++++++*     
        *++++++++++++* `)
	})


	// Swagger UI — available at http://localhost:8080/swagger/
	app.Get("/swagger/*", fiberSwagger.HandlerDefault)

	routes.Register(app)
	fmt.Print(configs.Env.Port)
	app.Listen(":" + configs.Env.Port)
}
