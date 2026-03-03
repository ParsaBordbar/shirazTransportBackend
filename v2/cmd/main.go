package main

import (
	"log"
	"shirazMetro/internal/configs"
	"shirazMetro/internal/routes"
	"fmt"
	"github.com/gofiber/fiber/v2"
)

func main() {

	if err := configs.LoadEnv(); err != nil {
		log.Fatalf("env error: %v", err)
	}

	if err := configs.LoadSchedule(); err != nil {
		log.Fatalf("schedule error: %v", err)
	}

	app := fiber.New()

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


	routes.Register(app)
	fmt.Print(configs.Env.Port)
	app.Listen(":" + configs.Env.Port)
}
