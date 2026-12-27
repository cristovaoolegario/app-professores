package api

import (
	"strconv"

	"github.com/jackc/pgx/v5/pgtype"

	"app-professores/internal/store"
)

const maxStudentsPerList = 200

func listTerms(r *request) (any, error) { return r.q.ListTerms(r.Context()) }

func createTerm(r *request) (any, error) {
	var in store.CreateTermParams
	if err := r.decode(&in); err != nil {
		return nil, err
	}
	term, err := r.q.CreateTerm(r.Context(), in)
	return created{term}, err
}

// putTerms define os períodos todos de um ano, por ordem. Os que já existem
// mudam de datas e mantêm as avaliações; os que sobram são apagados.
func putTerms(r *request) (any, error) {
	year, err := strconv.ParseInt(r.PathValue("year"), 10, 32)
	if err != nil || year < 2000 || year > 2100 {
		return nil, errNotFound
	}
	var in []struct {
		StartsOn pgtype.Date `json:"starts_on"`
		EndsOn   pgtype.Date `json:"ends_on"`
	}
	if err := r.decode(&in); err != nil {
		return nil, err
	}
	if err := r.manager(); err != nil {
		return nil, err
	}
	if len(in) == 0 || len(in) > 4 {
		return nil, invalid("de 1 a 4 períodos")
	}
	for i := 1; i < len(in); i++ {
		if !in[i].StartsOn.Time.After(in[i-1].EndsOn.Time) {
			return nil, invalid("cada período tem de começar depois de o anterior acabar")
		}
	}
	// #nosec G115 -- len(in) é no máximo 4
	last := int32(len(in))
	if err := r.q.DeleteTermsAfter(r.Context(), store.DeleteTermsAfterParams{SchoolYear: int32(year), Number: last}); err != nil {
		return nil, termInUse(err)
	}
	out := make([]store.PutTermRow, 0, len(in))
	number := int32(0)
	for _, t := range in {
		number++
		term, err := r.q.PutTerm(r.Context(), store.PutTermParams{
			SchoolYear: int32(year), Number: number, StartsOn: t.StartsOn, EndsOn: t.EndsOn,
		})
		if err != nil {
			return nil, err
		}
		out = append(out, term)
	}
	return out, nil
}

// archived escolhe entre as turmas ativas e, com ?archived=true, as arquivadas.
func (r *request) archived() bool { return r.URL.Query().Get("archived") == "true" }

func listClasses(r *request) (any, error) { return r.q.ListClasses(r.Context(), r.archived()) }

// createClass aceita também a primeira matéria e os alunos: entra tudo ou nada.
func createClass(r *request) (any, error) {
	var in struct {
		store.CreateClassParams
		Course   *store.CreateCourseParams `json:"course"` // class_id é ignorado
		Students []string                  `json:"students"`
	}
	err := r.decode(&in)
	if err != nil {
		return nil, err
	}
	if in.Name, err = text("name", in.Name); err != nil {
		return nil, err
	}
	if err := trimmed("school_name", in.SchoolName); err != nil {
		return nil, err
	}
	class, err := r.q.CreateClass(r.Context(), in.CreateClassParams)
	if err != nil {
		return nil, err
	}
	out := struct {
		store.CreateClassRow
		CourseID pgtype.UUID `json:"course_id"`
	}{CreateClassRow: class}
	if in.Course != nil {
		in.Course.ClassID = class.ID
		course, err := r.newCourse(*in.Course)
		if err != nil {
			return nil, err
		}
		out.CourseID = course.ID
	}
	if len(in.Students) > 0 {
		if err := r.enroll(class.ID, in.Students); err != nil {
			return nil, err
		}
	}
	return created{out}, nil
}

func listStudents(r *request) (any, error) {
	id, err := r.id("id")
	if err != nil {
		return nil, err
	}
	return r.q.ListStudents(r.Context(), id)
}

func addStudents(r *request) (any, error) {
	class, err := r.id("id")
	if err != nil {
		return nil, err
	}
	var in struct {
		Names []string `json:"names"`
	}
	if err := r.decode(&in); err != nil {
		return nil, err
	}
	if err := r.enroll(class, in.Names); err != nil {
		return nil, err
	}
	students, err := r.q.ListStudents(r.Context(), class)
	return created{students}, err
}

// enroll recebe a lista colada e numera a partir do último da chamada.
func (r *request) enroll(class pgtype.UUID, names []string) error {
	if len(names) == 0 || len(names) > maxStudentsPerList {
		return invalid("names: de 1 a 200 alunos por lista")
	}
	if err := r.q.LockClass(r.Context(), class); err != nil {
		return err
	}
	last, err := r.q.LastRollNumber(r.Context(), class)
	if err != nil {
		return err
	}
	for _, name := range names {
		if name, err = text("names", name); err != nil {
			return err
		}
		student, err := r.q.CreateStudent(r.Context(), name)
		if err != nil {
			return err
		}
		last++
		if err := r.q.Enroll(r.Context(), store.EnrollParams{ClassID: class, StudentID: student, RollNumber: last}); err != nil {
			return err
		}
	}
	return nil
}

func listCourses(r *request) (any, error) { return r.q.ListCourses(r.Context(), r.archived()) }

func createCourse(r *request) (any, error) {
	var in store.CreateCourseParams
	if err := r.decode(&in); err != nil {
		return nil, err
	}
	course, err := r.newCourse(in)
	return created{course}, err
}

// newCourse sem teacher_id atribui a matéria a quem a cria.
func (r *request) newCourse(in store.CreateCourseParams) (course store.CreateCourseRow, err error) {
	if in.Subject, err = text("subject", in.Subject); err != nil {
		return course, err
	}
	if !in.TeacherID.Valid {
		in.TeacherID = r.user
	}
	if err := r.activeTeacher(in.TeacherID); err != nil {
		return course, err
	}
	return r.q.CreateCourse(r.Context(), in)
}
