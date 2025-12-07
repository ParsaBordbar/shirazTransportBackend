package main

import (
	"log"
	"shirazMetro/internal/configs"
	"shirazMetro/internal/routes"

	"github.com/gofiber/fiber/v2"
)

func main() {

	if err := configs.LoadSchedule(); err != nil {
		log.Fatal("Config load error:", err)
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
	app.Listen(":2500")
}
